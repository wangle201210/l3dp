// This file implements the signed ordinary-merchant H5 transaction protocol.
// Primary reference: https://pay.wechatpay.cn/doc/v3/merchant/4012791834
package protocol

import (
	"context"
	"net/http"
	"net/netip"
	"net/url"

	"lina-plugin-l3dp/backend/internal/domain"
)

// createH5Payment uses a server-derived payer address and deployment-owned Wap scene.
func (s *Client) createH5Payment(ctx context.Context, in PaymentRequest) (PaymentCreated, error) {
	c := s.config.Wechat
	if _, err := netip.ParseAddr(in.ClientIP); err != nil || in.OpenID != "" {
		return PaymentCreated{}, domain.Invalid()
	}
	if c.H5SceneName == "" || len(c.H5SceneName) > 64 || c.H5SiteURL == "" || len(c.H5SiteURL) > 128 || !safeEndpoint(c.H5SiteURL) {
		return PaymentCreated{}, domain.Unavailable(nil)
	}
	request := struct {
		AppID       string   `json:"appid"`
		MerchantID  string   `json:"mchid"`
		Description string   `json:"description"`
		Number      string   `json:"out_trade_no"`
		NotifyURL   string   `json:"notify_url"`
		Amount      wxAmount `json:"amount"`
		Scene       struct {
			ClientIP string `json:"payer_client_ip"`
			H5       struct {
				Type string `json:"type"`
				Name string `json:"app_name"`
				URL  string `json:"app_url"`
			} `json:"h5_info"`
		} `json:"scene_info"`
	}{AppID: c.AppID, MerchantID: c.MerchantID, Description: in.Description, Number: in.Number, NotifyURL: c.PaymentNotifyURL, Amount: wxAmount{Total: in.AmountFen, Currency: "CNY"}}
	request.Scene.ClientIP = in.ClientIP
	request.Scene.H5.Type = "Wap"
	request.Scene.H5.Name = c.H5SceneName
	request.Scene.H5.URL = c.H5SiteURL
	var response struct {
		URL string `json:"h5_url"`
	}
	if err := s.wxRequest(ctx, http.MethodPost, "/v3/pay/transactions/h5", request, &response); err != nil {
		return PaymentCreated{}, err
	}
	u, err := url.Parse(response.URL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" || len(response.URL) > 4096 {
		return PaymentCreated{}, domain.Unavailable(nil)
	}
	// The signed provider URL expires after five minutes. Preserve its exact bytes and do not persist it as a prepay ID.
	return PaymentCreated{H5URL: response.URL}, nil
}
