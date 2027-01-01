package main

import "testing"

// TestTrimStamp RFC3339 时间戳显示层裁短为 HH:MM:SS。
func TestTrimStamp(t *testing.T) {
	cases := map[string]string{
		"2027-01-01T21:02:07+08:00 client: 已连接": "21:02:07 client: 已连接",
		"2027-01-01T09:00:00Z ok":               "09:00:00 ok",
		"plain log line":                        "plain log line",
		"":                                      "",
	}
	for in, want := range cases {
		if got := trimStamp(in); got != want {
			t.Errorf("trimStamp(%q) = %q，期望 %q", in, got, want)
		}
	}
}
