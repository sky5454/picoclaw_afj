package websearchconfig

import "testing"

func TestPrefersDuckDuckGoQuery(t *testing.T) {
	tests := []struct {
		name  string
		query string
		want  bool
	}{
		{name: "english words", query: "golang web search", want: true},
		{name: "english with numbers", query: "OpenAI o3 price 2026", want: true},
		{name: "chinese", query: "今天上海天气", want: false},
		{name: "mixed with han", query: "golang 中文 教程", want: false},
		{name: "numbers only", query: "2026 04 15", want: false},
		{name: "blank", query: "   ", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := prefersDuckDuckGoQuery(tt.query); got != tt.want {
				t.Fatalf("prefersDuckDuckGoQuery(%q) = %v, want %v", tt.query, got, tt.want)
			}
		})
	}
}

func TestPrefersDuckDuckGoQuery_DoesNotUseGlobalLanguageFallback(t *testing.T) {
	if prefersDuckDuckGoQuery("2026 04 15") {
		t.Fatal("numeric query should default to Sogou when no script-specific hint is present")
	}
}
