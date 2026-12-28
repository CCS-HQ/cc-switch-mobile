package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ccswitch-mobile/internal/client"
	"ccswitch-mobile/internal/model"
)

const (
	maxAvatarCacheBytes = 2 << 20
	avatarRetryCooldown = 60 * time.Second
)

func devicePrefix(deviceID string) string {
	sum := sha256.Sum256([]byte(deviceID))
	return hex.EncodeToString(sum[:8])
}

func avatarKey(deviceID, target, accountID, avatarURL string) string {
	sum := sha256.Sum256([]byte(target + "\x00" + accountID + "\x00" + strings.TrimSpace(avatarURL)))
	return devicePrefix(deviceID) + "_" + hex.EncodeToString(sum[:16])
}

func isSupportedRasterAvatar(b []byte) bool {
	if len(b) == 0 || len(b) > maxAvatarCacheBytes {
		return false
	}
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return true
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		return true
	case bytes.HasPrefix(b, []byte("GIF87a")), bytes.HasPrefix(b, []byte("GIF89a")):
		return true
	case len(b) >= 12 && bytes.Equal(b[0:4], []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP")):
		return true
	case len(b) >= 2 && bytes.Equal(b[0:2], []byte("BM")):
		return true
	default:
		return false
	}
}

func decodeDataImageAvatar(raw string) ([]byte, bool) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) > 256*1024 {
		return nil, false
	}
	meta, payload, ok := strings.Cut(trimmed, ",")
	if !ok {
		return nil, false
	}
	metaLower := strings.ToLower(meta)
	rest, ok := strings.CutPrefix(metaLower, "data:image/")
	if !ok {
		return nil, false
	}
	subtype, ok := strings.CutSuffix(rest, ";base64")
	if !ok {
		return nil, false
	}
	switch subtype {
	case "png", "jpeg", "jpg", "gif", "webp", "bmp":
	default:
		return nil, false
	}
	compact := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\r', '\n':
			return -1
		default:
			return r
		}
	}, payload)
	decoded, err := base64.StdEncoding.DecodeString(compact)
	if err != nil || !isSupportedRasterAvatar(decoded) {
		return nil, false
	}
	return decoded, true
}

func (s *Service) avatarDiskPath(key string) string {
	return filepath.Join(s.avatarDir, key+".img")
}

// AccountAvatar returns cached avatar bytes for the active desktop's account, or nil
// when unavailable (allowing the UI to render a clean initial fallback).
func (s *Service) AccountAvatar(target, accountID, avatarURL string) []byte {
	trimmed := strings.TrimSpace(avatarURL)
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "data:image/") {
		sum := sha256.Sum256([]byte(trimmed))
		dkey := "data_" + hex.EncodeToString(sum[:16])
		s.mu.RLock()
		if cached, ok := s.avatarMem[dkey]; ok {
			s.mu.RUnlock()
			return cached
		}
		s.mu.RUnlock()
		data, ok := decodeDataImageAvatar(trimmed)
		if !ok {
			return nil
		}
		s.mu.Lock()
		s.avatarMem[dkey] = data
		s.mu.Unlock()
		return data
	}

	s.mu.RLock()
	deviceID := s.state.ActiveDeviceID
	if deviceID == "" {
		s.mu.RUnlock()
		return nil
	}
	key := avatarKey(deviceID, target, accountID, trimmed)
	if cached, ok := s.avatarMem[key]; ok {
		s.mu.RUnlock()
		return cached
	}
	if s.avatarDiskMiss[key] {
		s.mu.RUnlock()
		return nil
	}
	s.mu.RUnlock()

	raw, err := os.ReadFile(s.avatarDiskPath(key))
	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil && isSupportedRasterAvatar(raw) {
		s.avatarMem[key] = raw
		return raw
	}
	s.avatarDiskMiss[key] = true
	return nil
}

func (s *Service) prefetchAvatars(session context.Context, deviceID string, c *client.Client, ov model.AuthOverview) {
	if c == nil || deviceID == "" {
		return
	}
	type task struct {
		target    string
		accountID string
		key       string
	}
	var tasks []task
	var loadedFromDisk bool

	for _, sec := range ov.Sections {
		for _, acc := range sec.Accounts {
			trimmed := strings.TrimSpace(acc.AvatarURL)
			if trimmed == "" || strings.HasPrefix(strings.ToLower(trimmed), "data:image/") {
				continue
			}
			key := avatarKey(deviceID, sec.Target, acc.ID, trimmed)
			s.mu.Lock()
			if s.closed || session.Err() != nil {
				s.mu.Unlock()
				return
			}
			if _, ok := s.avatarMem[key]; ok {
				s.mu.Unlock()
				continue
			}
			if s.avatarInflight[key] {
				s.mu.Unlock()
				continue
			}
			if failedAt, ok := s.avatarFailed[key]; ok && time.Since(failedAt) < avatarRetryCooldown {
				s.mu.Unlock()
				continue
			}
			s.mu.Unlock()

			if raw, err := os.ReadFile(s.avatarDiskPath(key)); err == nil && isSupportedRasterAvatar(raw) {
				s.mu.Lock()
				if !s.closed && session.Err() == nil {
					s.avatarMem[key] = raw
					delete(s.avatarDiskMiss, key)
					loadedFromDisk = true
				}
				s.mu.Unlock()
				continue
			}

			s.mu.Lock()
			if !s.closed && session.Err() == nil && !s.avatarInflight[key] {
				s.avatarInflight[key] = true
				tasks = append(tasks, task{target: sec.Target, accountID: acc.ID, key: key})
			}
			s.mu.Unlock()
		}
	}

	if loadedFromDisk {
		s.emit(TopicAuth)
	}

	for _, t := range tasks {
		go func(t task) {
			defer func() {
				s.mu.Lock()
				delete(s.avatarInflight, t.key)
				s.mu.Unlock()
			}()
			select {
			case s.avatarSem <- struct{}{}:
				defer func() { <-s.avatarSem }()
			case <-session.Done():
				return
			}
			data, err := c.GetAccountAvatar(session, t.target, t.accountID)
			if err != nil || !isSupportedRasterAvatar(data) {
				if session.Err() == nil {
					s.mu.Lock()
					s.avatarFailed[t.key] = time.Now()
					s.mu.Unlock()
				}
				return
			}
			_ = s.writeAvatarDisk(t.key, data)
			s.mu.Lock()
			if s.closed || session.Err() != nil {
				s.mu.Unlock()
				return
			}
			s.avatarMem[t.key] = data
			delete(s.avatarDiskMiss, t.key)
			delete(s.avatarFailed, t.key)
			s.mu.Unlock()
			s.emit(TopicAuth)
		}(t)
	}
}

func (s *Service) writeAvatarDisk(key string, data []byte) error {
	if s.avatarDir == "" {
		return nil
	}
	if err := os.MkdirAll(s.avatarDir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.avatarDir, "avatar-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.avatarDiskPath(key))
}

func (s *Service) purgeDeviceAvatarsLocked(deviceID string) {
	prefix := devicePrefix(deviceID) + "_"
	for k := range s.avatarMem {
		if strings.HasPrefix(k, prefix) {
			delete(s.avatarMem, k)
		}
	}
	for k := range s.avatarDiskMiss {
		if strings.HasPrefix(k, prefix) {
			delete(s.avatarDiskMiss, k)
		}
	}
	for k := range s.avatarFailed {
		if strings.HasPrefix(k, prefix) {
			delete(s.avatarFailed, k)
		}
	}
	if s.avatarDir == "" {
		return
	}
	entries, err := os.ReadDir(s.avatarDir)
	if err != nil {
		return
	}
	for _, ent := range entries {
		if !ent.IsDir() && strings.HasPrefix(ent.Name(), prefix) {
			_ = os.Remove(filepath.Join(s.avatarDir, ent.Name()))
		}
	}
}
