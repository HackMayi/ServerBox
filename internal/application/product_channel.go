package application

import (
	"errors"
	"net/url"
	"strings"
)

// These values are embedded by the builder, never read from user preferences.
var ProductChannel = "github"
var ProductUpdateURL = ""

func productUpdateSource() (string, error) {
	switch ProductChannel {
	case "github":
		if ProductUpdateURL != "" && ProductUpdateURL != productLatest {
			return "", errors.New("GitHub 渠道更新地址不匹配")
		}
		return productLatest, nil
	case "internal":
		u, err := url.Parse(ProductUpdateURL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" || !strings.HasSuffix(u.Path, "/latest.json") || strings.ContainsAny(ProductUpdateURL, "\\\r\n\t '") {
			return "", errors.New("内网渠道必须配置 HTTPS latest.json 地址")
		}
		for _, segment := range strings.Split(u.Path, "/") {
			if segment == "." || segment == ".." {
				return "", errors.New("内网更新路径不合法")
			}
		}
		return ProductUpdateURL, nil
	default:
		return "", errors.New("未知更新渠道")
	}
}

func productInternalURL(raw string) error {
	source, err := productUpdateSource()
	if err != nil {
		return err
	}
	base, _ := url.Parse(source)
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != base.Scheme || u.Host != base.Host || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" || strings.ContainsAny(raw, "\\\r\n") {
		return errors.New("更新地址不属于当前内网渠道")
	}
	if raw == source {
		return nil
	}
	prefix := strings.TrimSuffix(base.Path, "latest.json") + "releases/"
	if !strings.HasPrefix(u.Path, prefix) {
		return errors.New("非法内网发布资产路径")
	}
	parts := strings.Split(strings.TrimPrefix(u.Path, prefix), "/")
	if len(parts) != 2 || !productVersionPattern.MatchString(parts[0]) || strings.HasPrefix(parts[0], "v") || parts[1] == "" || parts[1] == "." || parts[1] == ".." {
		return errors.New("非法内网发布资产路径")
	}
	return nil
}

func productAssetURL(tag, name string) (string, error) {
	source, err := productUpdateSource()
	if err != nil {
		return "", err
	}
	if ProductChannel == "internal" {
		return strings.TrimSuffix(source, "latest.json") + "releases/" + strings.TrimPrefix(tag, "v") + "/" + name, nil
	}
	return "https://github.com/HackMayi/ServerBox/releases/download/" + tag + "/" + name, nil
}
