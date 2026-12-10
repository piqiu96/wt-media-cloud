package config

import (
	"strings"
	"testing"
)

func TestLoadWorkThresholds(t *testing.T) {
	dir := t.TempDir()
	writeValidConfig(t, dir)
	writeConfigFile(t, dir, "work/metrics.toml", "[baidu]\nhigh_potential_view_6h = 25\nviral_view_6h = 0\n")
	cfg, err := LoadFromDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	bd := cfg.Work.Baidu.WithDefaults()
	bl := cfg.Work.Bilibili.WithDefaults()
	if *bd.HighPotentialView6h != 25 || *bd.ViralView6h != 0 || *bd.HighPotentialView24h != *bl.HighPotentialView24h || *bl.HighPotentialView6h == 25 {
		t.Fatal(cfg.Work)
	}
	*clone(cfg).Work.Baidu.HighPotentialView6h = 0
	if *cfg.Work.Baidu.HighPotentialView6h != 25 {
		t.Fatal("cloned config shares writable thresholds")
	}
	writeConfigFile(t, dir, "work/metrics.toml", "[bilibili]\nhigh_potential_view_6h = 200\nviral_view_6h = 100\n")
	if _, err = LoadFromDir(dir); err == nil || !strings.Contains(err.Error(), "work/metrics.toml") {
		t.Fatal(err)
	}
}
