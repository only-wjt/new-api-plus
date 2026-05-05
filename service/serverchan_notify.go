package service

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/setting/system_setting"
)

func sendServerChanNotify(sendKey string, data dto.Notify) error {
	if sendKey == "" {
		common.SysLog("ServerChan SendKey is empty, skip sending")
		return nil
	}

	content := data.Content
	for _, value := range data.Values {
		content = strings.Replace(content, dto.ContentValueParam, fmt.Sprintf("%v", value), 1)
	}

	apiURL := fmt.Sprintf("https://sctapi.ftqq.com/%s.send", sendKey)

	formData := url.Values{}
	formData.Set("title", data.Title)
	formData.Set("desp", content)

	var req *http.Request
	var resp *http.Response
	var err error

	if system_setting.EnableWorker() {
		workerReq := &WorkerRequest{
			URL:    apiURL,
			Key:    system_setting.WorkerValidKey,
			Method: http.MethodPost,
			Headers: map[string]string{
				"Content-Type": "application/x-www-form-urlencoded",
				"User-Agent":   "NewAPI-ServerChan-Notify/1.0",
			},
			Body: []byte(formData.Encode()),
		}

		resp, err = DoWorkerRequest(workerReq)
		if err != nil {
			return fmt.Errorf("failed to send ServerChan request through worker: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return fmt.Errorf("ServerChan request failed with status code: %d", resp.StatusCode)
		}
	} else {
		fetchSetting := system_setting.GetFetchSetting()
		if err := common.ValidateURLWithFetchSetting(apiURL, fetchSetting.EnableSSRFProtection, fetchSetting.AllowPrivateIp, fetchSetting.DomainFilterMode, fetchSetting.IpFilterMode, fetchSetting.DomainList, fetchSetting.IpList, fetchSetting.AllowedPorts, fetchSetting.ApplyIPFilterForDomain); err != nil {
			return fmt.Errorf("request reject: %v", err)
		}

		req, err = http.NewRequest(http.MethodPost, apiURL, strings.NewReader(formData.Encode()))
		if err != nil {
			return fmt.Errorf("failed to create ServerChan request: %v", err)
		}

		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("User-Agent", "NewAPI-ServerChan-Notify/1.0")

		client := GetHttpClient()
		resp, err = client.Do(req)
		if err != nil {
			return fmt.Errorf("failed to send ServerChan request: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return fmt.Errorf("ServerChan request failed with status code: %d", resp.StatusCode)
		}
	}

	return nil
}
