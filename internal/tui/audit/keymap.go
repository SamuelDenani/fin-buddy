package audit

import "github.com/charmbracelet/bubbles/key"

type KeyMap struct {
	Tab          key.Binding
	ShiftTab     key.Binding
	Tab1         key.Binding
	Tab2         key.Binding
	Tab3         key.Binding
	Tab4         key.Binding
	Tab5         key.Binding
	Left         key.Binding
	Right        key.Binding
	ToggleMetric key.Binding
	Enter        key.Binding
	AIFetch      key.Binding
	Help         key.Binding
	Quit         key.Binding
}

var defaultKeyMap = KeyMap{
	Tab:          key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next tab")),
	ShiftTab:     key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("shift+tab", "prev tab")),
	Tab1:         key.NewBinding(key.WithKeys("1"), key.WithHelp("1", "heatmap")),
	Tab2:         key.NewBinding(key.WithKeys("2"), key.WithHelp("2", "transactions")),
	Tab3:         key.NewBinding(key.WithKeys("3"), key.WithHelp("3", "categories")),
	Tab4:         key.NewBinding(key.WithKeys("4"), key.WithHelp("4", "budgets")),
	Tab5:         key.NewBinding(key.WithKeys("5"), key.WithHelp("5", "insights")),
	Left:         key.NewBinding(key.WithKeys("left"), key.WithHelp("←", "prev month")),
	Right:        key.NewBinding(key.WithKeys("right"), key.WithHelp("→", "next month")),
	ToggleMetric: key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "toggle count/spend")),
	Enter:        key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "drill into day")),
	AIFetch:      key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "fetch AI take")),
	Help:         key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
	Quit:         key.NewBinding(key.WithKeys("q", "esc"), key.WithHelp("q", "quit")),
}
