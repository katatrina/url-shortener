package link

import (
	"bytes"
	_ "embed"
	"html/template"
)

const brandName = "tnyl"

// Pages shown on the redirect host. Self-contained: no external assets, so they render even when the frontend is down.
//
//go:embed pages/page.html
var pageHTML string

var pageTemplate = template.Must(template.New("page").Parse(pageHTML))

type redirectPages struct {
	blocked     []byte
	notFound    []byte
	serverError []byte
}

// newRedirectPages renders every page once, since their content only depends on frontendURL.
func newRedirectPages(frontendURL string) redirectPages {
	render := func(title, message string) []byte {
		var buf bytes.Buffer
		err := pageTemplate.Execute(&buf, map[string]string{
			"Brand":       brandName,
			"FrontendURL": frontendURL,
			"Title":       title,
			"Message":     message,
		})
		if err != nil {
			panic("render redirect page: " + err.Error())
		}
		return buf.Bytes()
	}

	return redirectPages{
		blocked: render("Link đã bị chặn",
			"Link này có thể dẫn tới trang lừa đảo hoặc phần mềm độc hại, nên đã bị chặn để bảo vệ bạn."),
		notFound: render("Không tìm thấy link",
			"Link này không tồn tại hoặc đã bị xóa. Hãy kiểm tra lại địa chỉ."),
		serverError: render("Đã có lỗi xảy ra",
			"Máy chủ đang gặp sự cố. Hãy thử lại sau ít phút."),
	}
}
