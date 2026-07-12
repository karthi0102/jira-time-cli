package jira

import "context"

type Myself struct {
	AccountID   string `json:"accountId"`
	DisplayName string `json:"displayName"`
}

func (c *Client) Myself(ctx context.Context) (*Myself, error) {
	var me Myself
	if err := c.do(ctx, "GET", "/rest/api/3/myself", nil, nil, &me); err != nil {
		return nil, err
	}
	return &me, nil
}
