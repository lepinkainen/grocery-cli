// Package api provides an HTTP client for the OurGroceries API.
package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
)

const baseURL = "https://www.ourgroceries.com"

// Version is set at build time via ldflags.
var Version = "dev"

// List represents a shopping list from OurGroceries.
type List struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ActiveCount int    `json:"activeCount"`
	VersionID   string `json:"versionId"`
}

// Item represents an item in a shopping list.
type Item struct {
	ID           string `json:"id"`
	Value        string `json:"value"`
	CrossedOffAt *int64 `json:"crossedOffAt"`
	CategoryID   string `json:"categoryId"`
}

// CrossedOff returns true if the item has been crossed off.
func (i Item) CrossedOff() bool {
	return i.CrossedOffAt != nil && *i.CrossedOffAt > 0
}

// ListDetail contains the full details of a list including its items.
type ListDetail struct {
	List  List   `json:"list"`
	Items []Item `json:"items"`
}

// Client is an HTTP client for the OurGroceries API.
type Client struct {
	http    *http.Client
	teamID  string
	baseURL string
}

// overviewResponse is the JSON response from getOverview.
type overviewResponse struct {
	ShoppingLists []List `json:"shoppingLists"`
}

// listResponse is the JSON response from getList.
type listResponse struct {
	List struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Items []Item `json:"items"`
	} `json:"list"`
}

// commandResponse is the generic JSON response from commands.
type commandResponse struct {
	ItemID string `json:"itemId"`
}

var teamIDRegex = regexp.MustCompile(`g_teamId\s*=\s*"([^"]+)"`)

// NewClient creates a new OurGroceries API client and authenticates.
func NewClient(email, password string) (*Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("creating cookie jar: %w", err)
	}

	c := &Client{
		http: &http.Client{
			Jar: jar,
		},
		baseURL: baseURL,
	}

	if err := c.signIn(email, password); err != nil {
		return nil, fmt.Errorf("signing in: %w", err)
	}

	return c, nil
}

func (c *Client) signIn(email, password string) error {
	// Step 1: POST credentials to get session cookie
	form := url.Values{
		"emailAddress": {email},
		"password":     {password},
		"action":       {"sign-in"},
	}

	req, err := http.NewRequest("POST", c.baseURL+"/sign-in", strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("creating sign-in request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "grocery-cli/"+Version)

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("executing sign-in request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	// Drain body, we only need the cookie
	_, _ = io.ReadAll(resp.Body)

	// Verify we got the auth cookie
	u, _ := url.Parse(c.baseURL)
	cookies := c.http.Jar.Cookies(u)
	hasAuth := false
	for _, cookie := range cookies {
		if cookie.Name == "ourgroceries-auth" {
			hasAuth = true
			break
		}
	}
	if !hasAuth {
		return fmt.Errorf("authentication failed (check credentials)")
	}

	// Step 2: GET /your-lists/ to extract teamId from HTML
	req, err = http.NewRequest("GET", c.baseURL+"/your-lists/", http.NoBody)
	if err != nil {
		return fmt.Errorf("creating lists request: %w", err)
	}
	req.Header.Set("User-Agent", "grocery-cli/"+Version)

	resp2, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("fetching lists page: %w", err)
	}
	defer func() { _ = resp2.Body.Close() }()

	body, err := io.ReadAll(resp2.Body)
	if err != nil {
		return fmt.Errorf("reading lists page: %w", err)
	}

	matches := teamIDRegex.FindSubmatch(body)
	if matches == nil {
		return fmt.Errorf("could not find team ID in response")
	}

	c.teamID = string(matches[1])
	return nil
}

func (c *Client) apiRequest(path string, command map[string]any) ([]byte, error) {
	command["teamId"] = c.teamID

	payload, err := json.Marshal(command)
	if err != nil {
		return nil, fmt.Errorf("marshaling command: %w", err)
	}

	req, err := http.NewRequest("POST", c.baseURL+path, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	req.Header.Set("Accept", "application/json, text/javascript, */*")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", baseURL)
	req.Header.Set("Referer", baseURL+"/your-lists/")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("User-Agent", "grocery-cli/"+Version)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("executing request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API returned status %d: %s", resp.StatusCode, string(body))
	}

	return body, nil
}

// GetOverview returns all shopping lists.
func (c *Client) GetOverview() ([]List, error) {
	body, err := c.apiRequest("/your-lists/", map[string]any{
		"command": "getOverview",
	})
	if err != nil {
		return nil, fmt.Errorf("getting overview: %w", err)
	}

	var resp overviewResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing overview response: %w", err)
	}

	return resp.ShoppingLists, nil
}

// GetList returns the items in a specific list.
func (c *Client) GetList(listID string) (*ListDetail, error) {
	body, err := c.apiRequest("/your-lists/list/"+listID, map[string]any{
		"command": "getList",
		"listId":  listID,
	})
	if err != nil {
		return nil, fmt.Errorf("getting list: %w", err)
	}

	var resp listResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing list response: %w", err)
	}

	return &ListDetail{
		List: List{
			ID:   resp.List.ID,
			Name: resp.List.Name,
		},
		Items: resp.List.Items,
	}, nil
}

// AddItem adds an item to a list and returns the new item's ID.
func (c *Client) AddItem(listID, value string, quantity int) (string, error) {
	cmd := map[string]any{
		"command": "insertItem",
		"listId":  listID,
		"value":   value,
	}
	if quantity > 1 {
		cmd["value"] = fmt.Sprintf("%s (x%d)", value, quantity)
	}

	body, err := c.apiRequest("/your-lists/list/"+listID, cmd)
	if err != nil {
		return "", fmt.Errorf("adding item: %w", err)
	}

	var resp commandResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return "", fmt.Errorf("parsing add item response: %w", err)
	}

	return resp.ItemID, nil
}

// SetItemCrossedOff sets the crossed off status of an item.
func (c *Client) SetItemCrossedOff(listID, itemID string, crossedOff bool) error {
	_, err := c.apiRequest("/your-lists/list/"+listID, map[string]any{
		"command":    "setItemCrossedOff",
		"listId":     listID,
		"itemId":     itemID,
		"crossedOff": crossedOff,
	})
	if err != nil {
		return fmt.Errorf("setting item crossed off: %w", err)
	}

	return nil
}

// DeleteItem permanently deletes an item from a list.
func (c *Client) DeleteItem(listID, itemID string) error {
	_, err := c.apiRequest("/your-lists/list/"+listID, map[string]any{
		"command": "deleteItem",
		"listId":  listID,
		"itemId":  itemID,
	})
	if err != nil {
		return fmt.Errorf("deleting item: %w", err)
	}

	return nil
}

// ParseOverviewResponse parses a raw JSON overview response. Exported for testing.
func ParseOverviewResponse(data []byte) ([]List, error) {
	var resp overviewResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("parsing overview response: %w", err)
	}
	return resp.ShoppingLists, nil
}

// ParseListResponse parses a raw JSON list response. Exported for testing.
func ParseListResponse(data []byte) (*ListDetail, error) {
	var resp listResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("parsing list response: %w", err)
	}
	return &ListDetail{
		List: List{
			ID:   resp.List.ID,
			Name: resp.List.Name,
		},
		Items: resp.List.Items,
	}, nil
}

// ExtractTeamID extracts the team ID from HTML response body. Exported for testing.
func ExtractTeamID(body []byte) (string, error) {
	matches := teamIDRegex.FindSubmatch(body)
	if matches == nil {
		return "", fmt.Errorf("could not find team ID in response")
	}
	return string(matches[1]), nil
}
