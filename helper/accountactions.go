package main

import "strings"

// AccountPrefs is the plugin-owned visibility/order configuration for accounts.
// When Follow is true the helper ignores Hidden/Order and follows Magpie's
// panelUsageHidden / usageOrder instead.
type AccountPrefs struct {
	Follow bool
	Hidden []string
	Order  []string
}

const (
	actionHide       = "hide"
	actionShow       = "show"
	actionMoveUp     = "move-up"
	actionMoveDown   = "move-down"
	actionShowAll    = "show-all"
	actionResetOrder = "reset-order"
	actionFollowOn   = "follow-on"
	actionFollowOff  = "follow-off"
)

type AccountAction struct {
	Kind string
	Key  string
}

type AccountMenuEntry struct {
	Key      string
	Provider string
	Title    string
	Visible  bool
}

// AccountPrefsFromConfig extracts the plugin-owned account prefs from Config.
func AccountPrefsFromConfig(cfg Config) AccountPrefs {
	return AccountPrefs{
		Follow: cfg.AccountsFollow,
		Hidden: append([]string(nil), cfg.HiddenAccounts...),
		Order:  append([]string(nil), cfg.AccountOrder...),
	}
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func uniqueNonEmpty(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, raw := range in {
		k := strings.TrimSpace(raw)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, k)
	}
	return out
}

func rawKeys(accounts []AccountQuota) []string {
	out := make([]string, 0, len(accounts))
	for _, a := range accounts {
		out = append(out, a.StableKey())
	}
	return out
}

// followSnapshot converts the current effective Follow layout into the manual
// Hidden/Order form: accounts of hidden providers become hidden pins, and Order
// records the effective visible order followed by the hidden pins.
func followSnapshot(accounts []AccountQuota, followHidden, followOrder []string) (hidden []string, order []string) {
	visible := FilterAndSortAccountsByProvider(accounts, followHidden, followOrder)
	visSet := make(map[string]bool, len(visible))
	order = make([]string, 0, len(accounts))
	for _, a := range visible {
		k := a.StableKey()
		order = append(order, k)
		visSet[k] = true
	}
	for _, a := range accounts {
		k := a.StableKey()
		if visSet[k] {
			continue
		}
		hidden = append(hidden, k)
		order = append(order, k)
	}
	return nonNilStrings(hidden), nonNilStrings(order)
}

// effectiveVisibleKeys returns the ordered StableKeys currently visible.
func effectiveVisibleKeys(prefs AccountPrefs, accounts []AccountQuota, followHidden, followOrder []string) []string {
	var visible []AccountQuota
	if prefs.Follow {
		visible = FilterAndSortAccountsByProvider(accounts, followHidden, followOrder)
	} else {
		visible = FilterAndSortAccounts(accounts, prefs.Hidden, prefs.Order)
	}
	return rawKeys(visible)
}

func effectiveHiddenKeys(prefs AccountPrefs, accounts []AccountQuota, followHidden, followOrder []string) []string {
	visSet := make(map[string]bool)
	for _, k := range effectiveVisibleKeys(prefs, accounts, followHidden, followOrder) {
		visSet[k] = true
	}
	var hidden []string
	for _, a := range accounts {
		k := a.StableKey()
		if !visSet[k] {
			hidden = append(hidden, k)
		}
	}
	return hidden
}

// BuildAccountMenuEntries lists visible accounts in their effective order first,
// then hidden accounts in raw order, so the quick menu shows every account once.
func BuildAccountMenuEntries(accounts []AccountQuota, prefs AccountPrefs, followHidden, followOrder []string) []AccountMenuEntry {
	byKey := make(map[string]AccountQuota, len(accounts))
	for _, a := range accounts {
		byKey[a.StableKey()] = a
	}
	visible := effectiveVisibleKeys(prefs, accounts, followHidden, followOrder)
	visSet := make(map[string]bool, len(visible))
	out := make([]AccountMenuEntry, 0, len(accounts))
	for _, k := range visible {
		a := byKey[k]
		out = append(out, AccountMenuEntry{Key: k, Provider: a.Provider, Title: a.DisplayTitle(), Visible: true})
		visSet[k] = true
	}
	for _, a := range accounts {
		k := a.StableKey()
		if visSet[k] {
			continue
		}
		out = append(out, AccountMenuEntry{Key: k, Provider: a.Provider, Title: a.DisplayTitle(), Visible: false})
	}
	return out
}

// ApplyAccountPrefs performs a quick-action edit on prefs. When Follow is on and
// the action actually changes what the HUD shows, it first snapshots the current
// effective Follow layout into the manual Hidden/Order lists and turns Follow off.
// No-op actions return ok=false and leave Follow untouched.
func ApplyAccountPrefs(prefs AccountPrefs, action AccountAction, accounts []AccountQuota, followHidden, followOrder []string) (AccountPrefs, bool) {
	prefs.Hidden = uniqueNonEmpty(prefs.Hidden)
	prefs.Order = uniqueNonEmpty(prefs.Order)

	ensureManual := func() {
		if !prefs.Follow {
			return
		}
		hidden, order := followSnapshot(accounts, followHidden, followOrder)
		prefs.Follow = false
		prefs.Hidden = hidden
		prefs.Order = order
	}

	known := make(map[string]bool, len(accounts))
	for _, a := range accounts {
		known[a.StableKey()] = true
	}
	key := strings.TrimSpace(action.Key)
	validKey := known[key]

	switch action.Kind {
	case actionFollowOn:
		if prefs.Follow {
			return prefs, false
		}
		prefs.Follow = true
		return prefs, true

	case actionFollowOff:
		if !prefs.Follow {
			return prefs, false
		}
		hidden, order := followSnapshot(accounts, followHidden, followOrder)
		prefs.Follow = false
		prefs.Hidden = hidden
		prefs.Order = order
		return prefs, true

	case actionHide:
		if !validKey {
			return prefs, false
		}
		vis := effectiveVisibleKeys(prefs, accounts, followHidden, followOrder)
		if !containsString(vis, key) {
			return prefs, false
		}
		ensureManual()
		prefs.Hidden = uniqueNonEmpty(append(prefs.Hidden, key))
		return prefs, true

	case actionShow:
		if !validKey {
			return prefs, false
		}
		hid := effectiveHiddenKeys(prefs, accounts, followHidden, followOrder)
		if !containsString(hid, key) {
			return prefs, false
		}
		ensureManual()
		next := make([]string, 0, len(prefs.Hidden))
		for _, k := range prefs.Hidden {
			if k != key {
				next = append(next, k)
			}
		}
		prefs.Hidden = nonNilStrings(next)
		return prefs, true

	case actionMoveUp, actionMoveDown:
		if !validKey {
			return prefs, false
		}
		vis := effectiveVisibleKeys(prefs, accounts, followHidden, followOrder)
		idx := -1
		for i, k := range vis {
			if k == key {
				idx = i
				break
			}
		}
		if idx < 0 {
			return prefs, false
		}
		target := idx - 1
		if action.Kind == actionMoveDown {
			target = idx + 1
		}
		if target < 0 || target >= len(vis) {
			return prefs, false
		}
		ensureManual()
		nextVis := append([]string(nil), vis...)
		nextVis[idx], nextVis[target] = nextVis[target], nextVis[idx]
		seen := make(map[string]bool, len(accounts))
		nextOrder := make([]string, 0, len(accounts))
		for _, k := range nextVis {
			nextOrder = append(nextOrder, k)
			seen[k] = true
		}
		visSet := make(map[string]bool, len(nextVis))
		for _, k := range nextVis {
			visSet[k] = true
		}
		for _, k := range prefs.Order {
			if seen[k] || visSet[k] {
				continue
			}
			nextOrder = append(nextOrder, k)
			seen[k] = true
		}
		hiddenSet := make(map[string]bool, len(prefs.Hidden))
		for _, k := range prefs.Hidden {
			hiddenSet[k] = true
		}
		for _, a := range accounts {
			k := a.StableKey()
			if hiddenSet[k] && !seen[k] {
				nextOrder = append(nextOrder, k)
				seen[k] = true
			}
		}
		prefs.Order = nextOrder
		return prefs, true

	case actionShowAll:
		if len(effectiveHiddenKeys(prefs, accounts, followHidden, followOrder)) == 0 {
			return prefs, false
		}
		ensureManual()
		prefs.Hidden = []string{}
		return prefs, true

	case actionResetOrder:
		before := effectiveVisibleKeys(prefs, accounts, followHidden, followOrder)
		// Compute the visible order after clearing the manual order while keeping
		// the effective hidden set as it is now.
		effectiveHidden := effectiveHiddenKeys(prefs, accounts, followHidden, followOrder)
		after := rawKeys(FilterAndSortAccounts(accounts, effectiveHidden, nil))
		if len(before) == len(after) {
			same := true
			for i := range before {
				if before[i] != after[i] {
					same = false
					break
				}
			}
			if same && (prefs.Follow || len(prefs.Order) == 0) {
				return prefs, false
			}
		}
		ensureManual()
		prefs.Order = []string{}
		return prefs, true
	}
	return prefs, false
}

// ApplyActionToConfig applies a quick action to the config in place and reports
// whether anything changed.
func ApplyActionToConfig(cfg *Config, action AccountAction, accounts []AccountQuota, followHidden, followOrder []string) bool {
	prefs := AccountPrefsFromConfig(*cfg)
	next, changed := ApplyAccountPrefs(prefs, action, accounts, followHidden, followOrder)
	if !changed {
		return false
	}
	cfg.AccountsFollow = next.Follow
	cfg.HiddenAccounts = nonNilStrings(next.Hidden)
	cfg.AccountOrder = nonNilStrings(next.Order)
	return true
}

func containsString(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
