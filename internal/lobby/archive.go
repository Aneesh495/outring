package lobby

import (
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/Aneesh495/outring/internal/evidence"
)

const pendingSuffix = ".pending.replay.json"

func (s *Server) save(code string, env evidence.Envelope) error {
	s.archiveMu.Lock()
	defer s.archiveMu.Unlock()
	if err := s.quota(); err != nil {
		return fmt.Errorf("archive: %w", err)
	}
	pending := filepath.Join(s.dir, code+pendingSuffix)
	final := filepath.Join(s.dir, code+".replay.json")
	for _, path := range []string{pending, final} {
		if _, err := os.Lstat(path); err == nil {
			return fmt.Errorf("archive name already occupied: %s", filepath.Base(path))
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if err := evidence.Write(pending, env); err != nil {
		return err
	}
	return s.publishArchive(code)
}

func (s *Server) publishArchive(code string) error {
	pending := filepath.Join(s.dir, code+pendingSuffix)
	final := filepath.Join(s.dir, code+".replay.json")
	// Link leaves a fully staged copy available through crashes or a name conflict.
	if err := os.Link(pending, final); err != nil {
		if !errors.Is(err, fs.ErrExist) {
			return err
		}
		a, aErr := os.Lstat(pending)
		b, bErr := os.Lstat(final)
		if aErr != nil || bErr != nil || !os.SameFile(a, b) {
			return fmt.Errorf("archive destination already occupied: %s", code)
		}
	}
	if err := evidence.SyncDirectory(s.dir); err != nil {
		return err
	}
	if err := os.Remove(pending); err != nil {
		return err
	}
	return evidence.SyncDirectory(s.dir)
}

func (s *Server) recoverArchives() error {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		code, ok := strings.CutSuffix(entry.Name(), pendingSuffix)
		if !ok || len(code) != 14 || !entry.Type().IsRegular() {
			continue
		}
		if _, err := hex.DecodeString(code); err != nil {
			continue
		}
		env, err := evidence.Read(filepath.Join(s.dir, entry.Name()))
		if err == nil {
			err = evidence.Verify(env, "", s.signing.Public().(ed25519.PublicKey))
		}
		if err == nil {
			err = s.publishArchive(code)
		}
		if err != nil {
			log.Printf("pending match %s preserved: %v", code, err)
		}
	}
	return nil
}
