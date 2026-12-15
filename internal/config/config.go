package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/cameronpyne-smith/specto/internal/ticket"
)

type Config struct {
	Tickets map[string]ticket.Repo
	Images  string
}

type file struct {
	Tickets map[string]string `json:"tickets"`
	Images  string            `json:"images"`
}

const (
	ImagesAuto   = "auto"
	ImagesSixel  = "sixel"
	ImagesBlocks = "blocks"
	ImagesOff    = "off"
)

func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("cannot locate the config folder: %w", err)
	}
	return filepath.Join(dir, "specto", "config.json"), nil
}

func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Config{Images: ImagesAuto}, nil
	}
	if err != nil {
		return Config{}, err
	}
	cfg, err := parse(data)
	if err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

func parse(data []byte) (Config, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var raw file
	if err := decoder.Decode(&raw); err != nil {
		return Config{}, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return Config{}, errors.New("unexpected content after the settings")
	}

	cfg := Config{Tickets: make(map[string]ticket.Repo, len(raw.Tickets)), Images: raw.Images}
	switch cfg.Images {
	case "":
		cfg.Images = ImagesAuto
	case ImagesAuto, ImagesSixel, ImagesBlocks, ImagesOff:
	default:
		return Config{}, fmt.Errorf("images: %q is not one of auto, sixel, blocks or off", raw.Images)
	}
	for source, target := range raw.Tickets {
		key := ticket.Global
		if source != ticket.Global {
			repo, err := ticket.ParseRepo(source)
			if err != nil {
				return Config{}, fmt.Errorf("tickets: %w (or %q for everywhere)", err, ticket.Global)
			}
			key = ticket.Key(repo)
		}
		if _, duplicate := cfg.Tickets[key]; duplicate {
			return Config{}, fmt.Errorf("tickets: %q is listed more than once", key)
		}
		repo, err := ticket.ParseRepo(target)
		if err != nil {
			return Config{}, fmt.Errorf("tickets: %q: %w", source, err)
		}
		cfg.Tickets[key] = repo
	}
	return cfg, nil
}
