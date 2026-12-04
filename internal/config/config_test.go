package config

import "testing"

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		want    Config
		wantErr bool
	}{
		{
			name: "default listen address",
			env:  map[string]string{},
			want: Config{ListenAddr: DefaultListenAddr},
		},
		{
			name: "port only",
			env:  map[string]string{"LISTEN_ADDR": ":9090"},
			want: Config{ListenAddr: ":9090"},
		},
		{
			name: "host and port",
			env:  map[string]string{"LISTEN_ADDR": "127.0.0.1:8081"},
			want: Config{ListenAddr: "127.0.0.1:8081"},
		},
		{
			name:    "port without colon",
			env:     map[string]string{"LISTEN_ADDR": "8080"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Load(func(key string) string { return tt.env[key] })
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Load() error = nil, want an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("Load() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
