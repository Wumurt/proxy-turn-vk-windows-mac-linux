package systemvpn

import (
	"errors"
	"net/netip"
)

const MaxSplitRoutes = 160

type SplitRule struct {
	Prefix netip.Prefix `json:"prefix"`
	Policy string       `json:"policy"`
}

type SplitConfig struct {
	Default string      `json:"default"`
	Rules   []SplitRule `json:"rules,omitempty"`
}

func (s *SplitConfig) validate() error {
	if s == nil {
		return nil
	}
	if (s.Default != "proxy" && s.Default != "direct") || len(s.Rules) > MaxSplitRoutes {
		return errors.New("некорректная политика или слишком много системных маршрутов")
	}
	for _, rule := range s.Rules {
		if !rule.Prefix.IsValid() || !rule.Prefix.Addr().Is4() || rule.Prefix != rule.Prefix.Masked() {
			return errors.New("системное правило должно содержать IPv4-сеть")
		}
		switch rule.Policy {
		case "proxy", "direct", "block":
		default:
			return errors.New("неизвестная политика системного маршрута")
		}
	}
	return nil
}
