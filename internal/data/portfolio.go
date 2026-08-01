package data

import (
	"os"
	"path/filepath"

	"github.com/jkerketta/stocktui/internal/models"
	"gopkg.in/yaml.v3"
)

const PortfolioPath = "portfolio.yaml"

func LoadPortfolio(path string) (*models.Portfolio, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &models.Portfolio{}, nil
		}
		return nil, err
	}
	var p models.Portfolio
	if err := yaml.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	if p.Holdings == nil {
		p.Holdings = []models.Holding{}
	}
	return &p, nil
}

// SavePortfolio writes the portfolio atomically: the data is written to a
// temp file in the same directory and renamed over the target, so a crash or
// failed write never leaves a truncated portfolio.yaml behind.
func SavePortfolio(path string, p *models.Portfolio) error {
	data, err := yaml.Marshal(p)
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".portfolio-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	// Remove the temp file if anything fails before the rename; a successful
	// rename leaves nothing to clean up.
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0644); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
