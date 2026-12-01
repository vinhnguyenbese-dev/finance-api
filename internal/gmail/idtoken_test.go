package gmail

import "testing"

func TestCheckPushSender(t *testing.T) {
	const sa = "push-invoker@example-project.iam.gserviceaccount.com"
	tests := []struct {
		name    string
		claims  map[string]any
		want    string // service account configured
		wantErr bool
	}{
		{name: "expected service account", claims: map[string]any{"email": sa, "email_verified": true}, want: sa},
		{name: "another service account", claims: map[string]any{"email": "other@x.iam.gserviceaccount.com", "email_verified": true}, want: sa, wantErr: true},
		{name: "email not verified", claims: map[string]any{"email": sa, "email_verified": false}, want: sa, wantErr: true},
		{name: "no email claim", claims: map[string]any{}, want: sa, wantErr: true},
		{name: "no service account configured", claims: map[string]any{"email": sa, "email_verified": true}, want: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := checkPushSender(tt.claims, tt.want); (err != nil) != tt.wantErr {
				t.Errorf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
