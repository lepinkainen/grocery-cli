package api

import (
	"testing"
)

func TestParseOverviewResponse(t *testing.T) {
	data := []byte(`{
		"shoppingLists": [
			{"id": "abc123", "name": "Groceries", "activeCount": 5, "versionId": "v1"},
			{"id": "def456", "name": "Hardware", "activeCount": 0, "versionId": "v2"}
		]
	}`)

	lists, err := ParseOverviewResponse(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(lists) != 2 {
		t.Fatalf("expected 2 lists, got %d", len(lists))
	}

	if lists[0].ID != "abc123" {
		t.Errorf("expected ID abc123, got %s", lists[0].ID)
	}
	if lists[0].Name != "Groceries" {
		t.Errorf("expected name Groceries, got %s", lists[0].Name)
	}
	if lists[0].ActiveCount != 5 {
		t.Errorf("expected active count 5, got %d", lists[0].ActiveCount)
	}
	if lists[0].VersionID != "v1" {
		t.Errorf("expected version v1, got %s", lists[0].VersionID)
	}
}

func TestParseListResponse(t *testing.T) {
	data := []byte(`{
		"list": {
			"id": "abc123",
			"name": "Groceries",
			"items": [
				{"id": "item1", "value": "Milk", "categoryId": "dairy"},
				{"id": "item2", "value": "Bread", "crossedOffAt": 1621230024000, "categoryId": "bakery"}
			]
		}
	}`)

	detail, err := ParseListResponse(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if detail.List.ID != "abc123" {
		t.Errorf("expected list ID abc123, got %s", detail.List.ID)
	}
	if len(detail.Items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(detail.Items))
	}
	if detail.Items[0].Value != "Milk" {
		t.Errorf("expected item value Milk, got %s", detail.Items[0].Value)
	}
	if detail.Items[0].CrossedOff() {
		t.Error("expected Milk to not be crossed off")
	}
	if !detail.Items[1].CrossedOff() {
		t.Error("expected Bread to be crossed off")
	}
}

func TestExtractTeamID(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		want    string
		wantErr bool
	}{
		{
			name: "valid team ID",
			body: `<html><script>var g_teamId = "team123abc";</script></html>`,
			want: "team123abc",
		},
		{
			name: "team ID with spaces around equals",
			body: `g_teamId  =  "myteam456"`,
			want: "myteam456",
		},
		{
			name:    "no team ID",
			body:    `<html><body>Login failed</body></html>`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ExtractTeamID([]byte(tt.body))
			if tt.wantErr {
				if err == nil {
					t.Error("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("expected %q, got %q", tt.want, got)
			}
		})
	}
}

func TestParseOverviewResponseInvalid(t *testing.T) {
	_, err := ParseOverviewResponse([]byte(`not json`))
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestParseListResponseInvalid(t *testing.T) {
	_, err := ParseListResponse([]byte(`not json`))
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}
