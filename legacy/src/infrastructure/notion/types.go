package notion

import "time"

// RichText represents a Notion rich text object.
type RichText struct {
	Type      string       `json:"type"`
	Text      *TextContent `json:"text,omitempty"`
	PlainText string       `json:"plain_text"`
}

// TextContent is the text content within a RichText object.
type TextContent struct {
	Content string `json:"content"`
	Link    *Link  `json:"link,omitempty"`
}

// Link represents a URL link in Notion text.
type Link struct {
	URL string `json:"url"`
}

// SelectOption represents a select/status property value.
type SelectOption struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
}

// DateProperty represents a date property value.
type DateProperty struct {
	Start string `json:"start"`
	End   string `json:"end,omitempty"`
}

// Person represents a Notion user in a people property.
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

// User represents a Notion user (from /v1/users endpoints).
type User struct {
	Object    string `json:"object"`
	ID        string `json:"id"`
	Type      string `json:"type"` // "person" or "bot"
	Name      string `json:"name,omitempty"`
	AvatarURL string `json:"avatar_url,omitempty"`
	Bot       *Bot   `json:"bot,omitempty"`
}

// Bot contains bot-specific user information.
type Bot struct {
	Owner         BotOwner `json:"owner"`
	WorkspaceName string   `json:"workspace_name,omitempty"`
}

// BotOwner identifies who owns the bot.
type BotOwner struct {
	Type string `json:"type"` // "workspace" or "user"
}

// Property represents a Notion page property (union type).
type Property struct {
	ID          string         `json:"id,omitempty"`
	Type        string         `json:"type,omitempty"`
	Title       []RichText     `json:"title,omitempty"`
	RichText    []RichText     `json:"rich_text,omitempty"`
	Select      *SelectOption  `json:"select,omitempty"`
	Status      *SelectOption  `json:"status,omitempty"`
	MultiSelect []SelectOption `json:"multi_select,omitempty"`
	Date        *DateProperty  `json:"date,omitempty"`
	People      []Person       `json:"people,omitempty"`
}

// Page represents a Notion page.
type Page struct {
	ID             string              `json:"id"`
	CreatedTime    time.Time           `json:"created_time"`
	LastEditedTime time.Time           `json:"last_edited_time"`
	Properties     map[string]Property `json:"properties"`
	URL            string              `json:"url"`
}

// Block represents a Notion block.
type Block struct {
	ID               string            `json:"id"`
	Type             string            `json:"type"`
	Paragraph        *ParagraphBlock   `json:"paragraph,omitempty"`
	Heading1         *HeadingBlock     `json:"heading_1,omitempty"`
	Heading2         *HeadingBlock     `json:"heading_2,omitempty"`
	Heading3         *HeadingBlock     `json:"heading_3,omitempty"`
	Code             *CodeBlock        `json:"code,omitempty"`
	BulletedListItem *ListItemBlock    `json:"bulleted_list_item,omitempty"`
	NumberedListItem *ListItemBlock    `json:"numbered_list_item,omitempty"`
}

// ParagraphBlock contains paragraph content.
type ParagraphBlock struct {
	RichText []RichText `json:"rich_text"`
}

// HeadingBlock contains heading content.
type HeadingBlock struct {
	RichText []RichText `json:"rich_text"`
}

// CodeBlock contains code content.
type CodeBlock struct {
	RichText []RichText `json:"rich_text"`
	Language string     `json:"language"`
}

// ListItemBlock contains list item content.
type ListItemBlock struct {
	RichText []RichText `json:"rich_text"`
}

// Comment represents a Notion comment.
type Comment struct {
	ID          string     `json:"id"`
	RichText    []RichText `json:"rich_text"`
	CreatedTime time.Time  `json:"created_time"`
	CreatedBy   Person     `json:"created_by"`
}

// Database represents a Notion database with its property schema.
type Database struct {
	ID         string                        `json:"id"`
	Title      []RichText                    `json:"title"`
	Properties map[string]DatabaseProperty   `json:"properties"`
	URL        string                        `json:"url"`
}

// DatabaseProperty describes a single property in a database schema.
type DatabaseProperty struct {
	ID          string               `json:"id"`
	Name        string               `json:"name"`
	Type        string               `json:"type"`
	Select      *SelectConfig        `json:"select,omitempty"`
	MultiSelect *SelectConfig        `json:"multi_select,omitempty"`
	Status      *StatusConfig        `json:"status,omitempty"`
}

// SelectConfig holds the options for a select or multi_select property.
type SelectConfig struct {
	Options []SelectOption `json:"options"`
}

// StatusConfig holds status groups and options.
type StatusConfig struct {
	Options []SelectOption `json:"options"`
	Groups  []StatusGroup  `json:"groups,omitempty"`
}

// StatusGroup represents a status grouping (e.g. "To-do", "In progress", "Complete").
type StatusGroup struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	OptionIDs []string `json:"option_ids"`
}

// QueryResult is a paginated database query response.
type QueryResult struct {
	Results    []Page  `json:"results"`
	HasMore    bool    `json:"has_more"`
	NextCursor *string `json:"next_cursor"`
}

// BlocksResult is a paginated blocks response.
type BlocksResult struct {
	Results    []Block `json:"results"`
	HasMore    bool    `json:"has_more"`
	NextCursor *string `json:"next_cursor"`
}

// PropertyItemListResponse is the response from "Retrieve a page property item"
// for paginated property types (e.g. rich_text). Database/page responses often
// omit rich_text content; this endpoint returns the full value.
type PropertyItemListResponse struct {
	Object     string                 `json:"object"`
	Results    []PropertyItemResult   `json:"results"`
	NextCursor *string                `json:"next_cursor"`
	HasMore    bool                   `json:"has_more"`
}

// PropertyItemResult is one item in a paginated property list (e.g. one rich_text span).
type PropertyItemResult struct {
	Object   string   `json:"object"`
	ID      string   `json:"id"`
	Type    string   `json:"type"`
	RichText *RichText `json:"rich_text,omitempty"`
}

// CommentsResult is a paginated comments response.
type CommentsResult struct {
	Results    []Comment `json:"results"`
	HasMore    bool      `json:"has_more"`
	NextCursor *string   `json:"next_cursor"`
}

// DatabaseFilter represents a compound filter for database queries.
type DatabaseFilter struct {
	And []PropertyFilter `json:"and,omitempty"`
	Or  []PropertyFilter `json:"or,omitempty"`
}

// PropertyFilter represents a single property filter.
type PropertyFilter struct {
	Property string        `json:"property"`
	Select   *SelectFilter `json:"select,omitempty"`
	Status   *StatusFilter `json:"status,omitempty"`
	People   *PeopleFilter `json:"people,omitempty"`
}

// SelectFilter filters on select properties.
type SelectFilter struct {
	Equals string `json:"equals"`
}

// StatusFilter filters on status properties.
type StatusFilter struct {
	Equals string `json:"equals"`
}

// PeopleFilter filters on people properties.
type PeopleFilter struct {
	Contains string `json:"contains"`
}

// QueryDatabaseRequest is the body for POST /v1/databases/{id}/query.
type QueryDatabaseRequest struct {
	Filter      *DatabaseFilter `json:"filter,omitempty"`
	StartCursor *string         `json:"start_cursor,omitempty"`
	PageSize    int             `json:"page_size,omitempty"`
}

// CreateCommentRequest is the body for POST /v1/comments.
type CreateCommentRequest struct {
	Parent   CommentParent `json:"parent"`
	RichText []RichText    `json:"rich_text"`
}

// CommentParent identifies the page a comment belongs to.
type CommentParent struct {
	PageID string `json:"page_id"`
}

// UpdatePageRequest is the body for PATCH /v1/pages/{id}.
type UpdatePageRequest struct {
	Properties map[string]Property `json:"properties"`
}

// APIError represents an error response from the Notion API.
type APIError struct {
	Status  int    `json:"status"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *APIError) Error() string {
	return e.Message
}
