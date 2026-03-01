# OurGroceries API Documentation

This document describes the OurGroceries web API as used by `grocery-cli`. The API is undocumented/unofficial and was reverse-engineered from the OurGroceries web application.

## Base URL

```
https://www.ourgroceries.com
```

## Authentication

Authentication is cookie-based and requires two steps.

### Step 1: Sign In

Obtain a session cookie by posting credentials.

```
POST /sign-in
Content-Type: application/x-www-form-urlencoded
User-Agent: grocery-cli/{VERSION}
```

**Request body** (URL-encoded form):

| Field          | Value            |
|----------------|------------------|
| `emailAddress` | User email       |
| `password`     | User password    |
| `action`       | `"sign-in"`      |

**Response**: Sets `ourgroceries-auth` cookie on success. The response body is not used.

**Error detection**: If the `ourgroceries-auth` cookie is absent after the request, authentication failed (invalid credentials).

### Step 2: Extract Team ID

The team ID is embedded in the HTML of the lists page and must be scraped.

```
GET /your-lists/
User-Agent: grocery-cli/{VERSION}
Cookie: ourgroceries-auth=...
```

**Response**: HTML page containing JavaScript with:

```javascript
var g_teamId = "TEAM_ID_HERE";
```

**Extraction regex**: `g_teamId\s*=\s*"([^"]+)"`

The extracted `teamId` is required in every subsequent API request.

---

## API Request Format

All data commands use the same request structure:

```
POST {path}
Accept: application/json, text/javascript, */*
Content-Type: application/json
Origin: https://www.ourgroceries.com
Referer: https://www.ourgroceries.com/your-lists/
X-Requested-With: XMLHttpRequest
User-Agent: grocery-cli/{VERSION}
Cookie: ourgroceries-auth=...
```

**Request body**: JSON object with a `command` field and a `teamId` field (injected by the client). Additional fields vary by command.

**Error handling**: Any response with a status code other than `200` is treated as an error. The response body is included in the error message.

---

## Commands

### getOverview

Returns all shopping lists for the authenticated user.

**Endpoint**: `POST /your-lists/`

**Request body**:
```json
{
  "command": "getOverview",
  "teamId": "{teamId}"
}
```

**Response**:
```json
{
  "shoppingLists": [
    {
      "id": "abc123",
      "name": "Groceries",
      "activeCount": 5,
      "versionId": "v1"
    },
    {
      "id": "def456",
      "name": "Hardware",
      "activeCount": 0,
      "versionId": "v2"
    }
  ]
}
```

| Field         | Type     | Description                                       |
|---------------|----------|---------------------------------------------------|
| `id`          | `string` | Unique list identifier                            |
| `name`        | `string` | Display name of the list                          |
| `activeCount` | `int`    | Number of non-crossed-off items                   |
| `versionId`   | `string` | Opaque version hash; changes when list is modified |

The `versionId` is used for cache invalidation: if it hasn't changed since the last fetch, the item list doesn't need to be re-fetched.

---

### getList

Returns the full details and items of a specific list.

**Endpoint**: `POST /your-lists/list/{listId}`

**Request body**:
```json
{
  "command": "getList",
  "listId": "{listId}",
  "teamId": "{teamId}"
}
```

**Response**:
```json
{
  "list": {
    "id": "abc123",
    "name": "Groceries",
    "items": [
      {
        "id": "item1",
        "value": "Milk",
        "crossedOffAt": null,
        "categoryId": "dairy"
      },
      {
        "id": "item2",
        "value": "Bread",
        "crossedOffAt": 1621230024000,
        "categoryId": "bakery"
      }
    ]
  }
}
```

| Field          | Type              | Description                                                     |
|----------------|-------------------|-----------------------------------------------------------------|
| `id`           | `string`          | Unique item identifier                                          |
| `value`        | `string`          | Display text of the item (may include quantity like `"Eggs (x12)"`) |
| `crossedOffAt` | `number \| null`  | Unix timestamp in **milliseconds** when crossed off; `null` or `0` if active |
| `categoryId`   | `string`          | Category assignment identifier                                  |

**Crossed-off logic**: An item is considered crossed off when `crossedOffAt` is non-null AND greater than `0`.

---

### insertItem

Adds a new item to a list.

**Endpoint**: `POST /your-lists/list/{listId}`

**Request body**:
```json
{
  "command": "insertItem",
  "listId": "{listId}",
  "value": "Eggs",
  "teamId": "{teamId}"
}
```

**Quantity convention**: When quantity > 1, the value is formatted as `"{name} (x{quantity})"`. For example: `"Eggs (x12)"`. This is a display convention, not an API-level field.

**Response**:
```json
{
  "itemId": "newitem789"
}
```

| Field    | Type     | Description                  |
|----------|----------|------------------------------|
| `itemId` | `string` | Unique ID of the created item |

---

### setItemCrossedOff

Marks an item as crossed off (checked) or uncrossed (unchecked).

**Endpoint**: `POST /your-lists/list/{listId}`

**Request body**:
```json
{
  "command": "setItemCrossedOff",
  "listId": "{listId}",
  "itemId": "{itemId}",
  "crossedOff": true,
  "teamId": "{teamId}"
}
```

| Field        | Type      | Description                            |
|--------------|-----------|----------------------------------------|
| `crossedOff` | `boolean` | `true` to check off, `false` to uncheck |

**Response**:
```json
{
  "itemId": "{itemId}"
}
```

---

### deleteItem

Permanently deletes an item from a list.

**Endpoint**: `POST /your-lists/list/{listId}`

**Request body**:
```json
{
  "command": "deleteItem",
  "listId": "{listId}",
  "itemId": "{itemId}",
  "teamId": "{teamId}"
}
```

**Response**:
Returns an updated `list` object (same shape as `getList` response's `list` field).

---

## Authentication Configuration

The client requires two environment variables (can also be provided via a `.env` file):

| Variable      | Description    |
|---------------|----------------|
| `OG_EMAIL`    | User email     |
| `OG_PASSWORD` | User password  |

---

## Caching Strategy

The client uses a local SQLite database to cache lists and items:

1. **Lists**: Fetched via `getOverview` on every operation that needs list data. Each list's `versionId` is stored.
2. **Items**: Only re-fetched via `getList` when the list's `versionId` has changed since the last item sync. This avoids unnecessary API calls for unchanged lists.
3. **Resolution**: Lists can be referenced by name or ID. The client resolves names to IDs via the local cache after syncing.

---

## Summary of Endpoints

| Command             | Method | Path                          | Purpose                    |
|---------------------|--------|-------------------------------|----------------------------|
| (sign-in)           | POST   | `/sign-in`                    | Authenticate, get cookie   |
| (team ID extraction)| GET    | `/your-lists/`                | Scrape teamId from HTML    |
| `getOverview`       | POST   | `/your-lists/`                | List all shopping lists    |
| `getList`           | POST   | `/your-lists/list/{listId}`   | Get items in a list        |
| `insertItem`        | POST   | `/your-lists/list/{listId}`   | Add item to a list         |
| `setItemCrossedOff` | POST   | `/your-lists/list/{listId}`   | Check/uncheck an item      |
| `deleteItem`        | POST   | `/your-lists/list/{listId}`   | Permanently delete an item |
