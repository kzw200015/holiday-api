// Package holidaycn 实现基于 GitHub NateScarlet/holiday-cn 仓库的节假日外部数据源适配器。
// 本包仅由 internal/app 装配，业务层只依赖 holiday.Source 接口。
package holidaycn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kzw200015/holiday-api/internal/holiday"
)

// maxBodyBytes 单年节假日 JSON 文件的响应体上限，防止上游异常返回超大内容耗尽内存。
const maxBodyBytes = 4 << 20

// Client holiday-cn 的 HTTP 数据源客户端。
type Client struct {
	baseURL    string
	userAgent  string
	httpClient *http.Client
}

var _ holiday.Source = (*Client)(nil)

// Options 构造 holiday-cn 客户端的参数。
type Options struct {
	BaseURL   string
	UserAgent string
	Timeout   time.Duration
	Proxy     string
	// Transport 可选，测试中可注入 FakeTransport；为 nil 时克隆 http.DefaultTransport。
	Transport http.RoundTripper
}

// New 构造 holiday-cn 客户端；禁止自动跟随重定向，数据源 URL 被重定向视为拉取失败。
func New(opts Options) *Client {
	tr := opts.Transport
	if tr == nil {
		cloned := http.DefaultTransport.(*http.Transport).Clone()
		cloned.ResponseHeaderTimeout = opts.Timeout
		if opts.Proxy != "" {
			proxyURL, err := url.Parse(opts.Proxy)
			if err != nil {
				panic(fmt.Sprintf("holidaycn: invalid proxy URL: %v", err))
			}
			cloned.Proxy = http.ProxyURL(proxyURL)
		}
		tr = cloned
	}

	return &Client{
		baseURL:   strings.TrimRight(opts.BaseURL, "/"),
		userAgent: opts.UserAgent,
		httpClient: &http.Client{
			Transport: tr,
			Timeout:   opts.Timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

type yearPayload struct {
	Days []rawDay `json:"days"`
}

type rawDay struct {
	Name     string `json:"name"`
	Date     string `json:"date"`
	IsOffDay bool   `json:"isOffDay"`
}

// FetchYear 拉取指定年份的节假日安排并严格校验格式；HTTP 404 视为该年尚未发布，返回空切片。
func (c *Client) FetchYear(ctx context.Context, year int) ([]holiday.Day, error) {
	reqURL := fmt.Sprintf("%s/%d.json", c.baseURL, year)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, &holiday.SourceError{Year: year, Kind: holiday.SourceErrorFetch, Err: err}
	}
	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, &holiday.SourceError{Year: year, Kind: holiday.SourceErrorFetch, Err: unwrapURLError(err)}
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, &holiday.SourceError{
			Year: year,
			Kind: holiday.SourceErrorFetch,
			Err:  fmt.Errorf("HTTP %d", resp.StatusCode),
		}
	}

	body, err := readBodyLimit(resp.Body, maxBodyBytes)
	if err != nil {
		return nil, &holiday.SourceError{Year: year, Kind: holiday.SourceErrorFetch, Err: err}
	}

	// raw.githubusercontent.com 按 text/plain 返回 .json 文件，直接按字节解码 JSON
	var payload yearPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, &holiday.SourceError{Year: year, Kind: holiday.SourceErrorInvalidPayload, Err: err}
	}

	days := make([]holiday.Day, 0, len(payload.Days))
	for _, raw := range payload.Days {
		d, ok := holiday.ParseDate(raw.Date)
		if !ok {
			return nil, &holiday.SourceError{
				Year: year,
				Kind: holiday.SourceErrorInvalidPayload,
				Err:  fmt.Errorf("非法日期 %q", raw.Date),
			}
		}
		days = append(days, holiday.Day{
			Date:     d,
			IsOffDay: raw.IsOffDay,
			Name:     raw.Name,
		})
	}
	return days, nil
}

func readBodyLimit(r io.Reader, limit int) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(b) > limit {
		return nil, errors.New("response too large")
	}
	return b, nil
}

func unwrapURLError(err error) error {
	if urlErr, ok := errors.AsType[*url.Error](err); ok {
		return urlErr.Err
	}
	return err
}
