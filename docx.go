package main

// Xuất bản sớ ra Word (.docx) — tự tạo gói OOXML bằng thư viện chuẩn,
// không cần thư viện ngoài. Mở được bằng Microsoft Word và LibreOffice.

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
)

func xmlEscape(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;",
	)
	return r.Replace(s)
}

// twips: 1 mm = 56.6929 twips (đơn vị khổ giấy trong OOXML)
func mmToTwips(mm float64) int { return int(mm*56.6929 + 0.5) }

func docxParagraph(text, font string, sizeHalfPoints int, bold, center, italic bool, color string) string {
	var b strings.Builder
	b.WriteString("<w:p><w:pPr>")
	if center {
		b.WriteString(`<w:jc w:val="center"/>`)
	}
	b.WriteString(`<w:spacing w:after="140" w:line="360" w:lineRule="auto"/></w:pPr>`)
	b.WriteString("<w:r><w:rPr>")
	fmt.Fprintf(&b, `<w:rFonts w:ascii="%s" w:hAnsi="%s" w:eastAsia="%s" w:cs="%s"/>`,
		font, font, font, font)
	fmt.Fprintf(&b, `<w:sz w:val="%d"/><w:szCs w:val="%d"/>`, sizeHalfPoints, sizeHalfPoints)
	if bold {
		b.WriteString("<w:b/>")
	}
	if italic {
		b.WriteString("<w:i/>")
	}
	if color != "" {
		fmt.Fprintf(&b, `<w:color w:val="%s"/>`, color)
	}
	b.WriteString("</w:rPr>")
	fmt.Fprintf(&b, `<w:t xml:space="preserve">%s</w:t>`, xmlEscape(text))
	b.WriteString("</w:r></w:p>")
	return b.String()
}

// buildDocx dựng file .docx theo đúng chế độ đang chọn:
// mode = "vi" | "han" | "both"; yellow = giấy vàng chữ Hán dọc.
func buildDocx(resp RenderResp, mode string, showPhien, yellow bool, paper Paper) ([]byte, error) {
	const fontHan = "Noto Serif TC"
	const fontVI = "Times New Roman"
	var body strings.Builder

	if yellow {
		// Giấy vàng: chỉ Hán tự, chữ dọc phải -> trái (textDirection tbRl ở sectPr).
		han := ""
		for _, s := range resp.Segments {
			han += s.Han
		}
		body.WriteString(docxParagraph(han, fontHan, 44, false, false, false, "2B2118"))
	} else {
		body.WriteString(docxParagraph(resp.Template.Ten, fontVI, 36, true, true, false, "7B1E1E"))
		for _, s := range resp.Segments {
			if mode != "vi" && strings.TrimSpace(s.Han) != "" {
				body.WriteString(docxParagraph(s.Han, fontHan, 32, false, false, false, "2B2118"))
			}
			if showPhien && mode != "vi" && strings.TrimSpace(s.PhienAm) != "" {
				body.WriteString(docxParagraph(s.PhienAm, fontVI, 24, false, false, true, "6B4E12"))
			}
			if mode != "han" && strings.TrimSpace(s.DichNghia) != "" {
				body.WriteString(docxParagraph(s.DichNghia, fontVI, 28, false, false, false, "2B2118"))
			}
		}
	}

	textDir := ""
	if yellow {
		textDir = `<w:textDirection w:val="tbRl"/>`
	}
	document := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` +
		body.String() +
		fmt.Sprintf(`<w:sectPr><w:pgSz w:w="%d" w:h="%d"/>`+
			`<w:pgMar w:top="720" w:right="720" w:bottom="720" w:left="720" w:header="360" w:footer="360" w:gutter="0"/>%s</w:sectPr>`,
			mmToTwips(paper.W), mmToTwips(paper.H), textDir) +
		`</w:body></w:document>`

	contentTypes := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
		`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>` +
		`</Types>`
	rels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>` +
		`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>` +
		`</Relationships>`
	core := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" ` +
		`xmlns:dc="http://purl.org/dc/elements/1.1/">` +
		`<dc:title>` + xmlEscape(resp.Template.Ten) + `</dc:title>` +
		`<dc:creator>QuangDev Sớ</dc:creator></cp:coreProperties>`

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range map[string]string{
		"[Content_Types].xml": contentTypes,
		"_rels/.rels":         rels,
		"word/document.xml":   document,
		"docProps/core.xml":   core,
	} {
		fw, err := zw.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := fw.Write([]byte(content)); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
