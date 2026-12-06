// 本文件定义 Unix socket 上的版本化 JSON 请求/响应。
package necah

import "encoding/json"

const SchemaVersion = 1

// Request 是 neca-web 发给 necah 的唯一请求体。
type Request struct {
	SchemaVersion int             `json:"schemaVersion"`
	RequestID     string          `json:"requestId"`
	Operation     string          `json:"operation"`
	Params        json.RawMessage `json:"params,omitempty"`
}

// Response 是 necah 的响应体。
type Response struct {
	SchemaVersion int        `json:"schemaVersion"`
	RequestID     string     `json:"requestId"`
	OK            bool       `json:"ok"`
	Data          any        `json:"data,omitempty"`
	Error         *WireError `json:"error,omitempty"`
}

// WireError 是稳定错误码；不返回底层路径或秘密。
type WireError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Params 是当前只读方法共用的参数。
type Params struct {
	Platform string `json:"platform,omitempty"`
	Name     string `json:"name,omitempty"`
	Limit    int    `json:"limit,omitempty"`
	Profile  string `json:"profile,omitempty"`
	Days     int    `json:"days,omitempty"`
	Server   bool   `json:"server,omitempty"`
	DryRun   bool   `json:"dryRun,omitempty"`
	Confirm  bool   `json:"confirm,omitempty"`
	Reason   string `json:"reason,omitempty"`
}
