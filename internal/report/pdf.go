package report

import (
	"fmt"
	"io"
	"math"
	"time"

	"codeberg.org/go-pdf/fpdf"
)

const (
	pageMargin  = 18.0
	pageWidth   = 210.0 - 2*pageMargin
	chartHeight = 45.0
	rowHeight   = 6.5
	dayFormat   = "02/01/2006"
	font        = "Helvetica"
)

type document struct {
	*fpdf.Fpdf
	// text converts to the character set of the built-in fonts, which includes the euro sign.
	text func(string) string
}

// WritePDF writes the report as an A4 document.
func WritePDF(w io.Writer, r Report, now time.Time) error {
	pdf := fpdf.New("P", "mm", "A4", "")
	d := document{pdf, pdf.UnicodeTranslatorFromDescriptor("cp1252")}
	d.SetCreationDate(now)
	d.SetTitle("Solar production report", true)
	d.SetMargins(pageMargin, pageMargin, pageMargin)
	d.SetAutoPageBreak(true, pageMargin)
	d.AliasNbPages("")
	d.SetFooterFunc(func() {
		d.SetY(-12)
		d.style("", 8, 110)
		d.CellFormat(pageWidth/2, 5, d.text("Created "+now.Format(dayFormat+" 15:04")), "", 0, "L", false, 0, "")
		d.CellFormat(pageWidth/2, 5, fmt.Sprintf("Page %d of {nb}", d.PageNo()), "", 0, "R", false, 0, "")
	})
	d.AddPage()

	d.style("B", 18, 25)
	d.CellFormat(0, 9, d.text("Solar production report"), "", 1, "L", false, 0, "")
	d.style("", 11, 110)
	if len(r.Days) == 0 {
		d.CellFormat(0, 7, d.text("Nothing was recorded in this period."), "", 1, "L", false, 0, "")
		return d.Output(w)
	}
	d.CellFormat(0, 7, d.text(r.First.Format(dayFormat)+" – "+r.Last.Format(dayFormat)), "", 1, "L", false, 0, "")
	d.Ln(4)
	d.summary(r)
	d.chart(r)
	d.table(r)
	d.notes(r)
	return d.Output(w)
}

func (d document) style(weight string, size float64, grey int) {
	d.SetFont(font, weight, size)
	d.SetTextColor(grey, grey, grey)
}

func (d document) summary(r Report) {
	items := [][2]string{
		{"Produced", kilowattHours(r.EnergyWh)},
		{"Estimated earnings", euros(r.Earnings)},
		{"Highest 5-minute power", watts(r.PeakPowerW)},
		{"Daily average", kilowattHours(r.EnergyWh / float64(len(r.Days)))},
	}
	if r.Best != nil && r.Worst != nil {
		items = append(items,
			[2]string{"Best day", kilowattHours(r.Best.EnergyWh) + " on " + r.Best.Day.Format(dayFormat)},
			[2]string{"Weakest day", kilowattHours(r.Worst.EnergyWh) + " on " + r.Worst.Day.Format(dayFormat)})
	}
	if r.PreviousYearWh != nil && *r.PreviousYearWh > 0 {
		change := (r.EnergyWh / *r.PreviousYearWh - 1) * 100
		items = append(items, [2]string{"Same days last year", fmt.Sprintf("%s (%+.0f%%)", kilowattHours(*r.PreviousYearWh), change)})
	}
	for _, item := range items {
		d.style("", 10, 110)
		d.CellFormat(55, rowHeight, d.text(item[0]), "", 0, "L", false, 0, "")
		d.style("B", 10, 25)
		d.CellFormat(0, rowHeight, d.text(item[1]), "", 1, "L", false, 0, "")
	}
	d.Ln(4)
}

func (d document) chart(r Report) {
	highest := 0.0
	for _, row := range r.Rows {
		highest = math.Max(highest, row.EnergyWh)
	}
	if highest == 0 {
		return
	}
	d.style("B", 11, 25)
	d.CellFormat(0, 7, d.text(fmt.Sprintf("Energy per %s (highest: %s)", unit(r), kilowattHours(highest))), "", 1, "L", false, 0, "")
	bottom := d.GetY() + chartHeight
	slot := pageWidth / float64(len(r.Rows))
	width := math.Min(slot*0.8, 8)
	d.style("", 7, 110)
	for i, row := range r.Rows {
		d.SetFillColor(37, 125, 224)
		if row.IncompleteDays > 0 {
			d.SetFillColor(157, 200, 247)
		}
		centre := pageMargin + slot*(float64(i)+0.5)
		height := row.EnergyWh / highest * (chartHeight - 2)
		d.Rect(centre-width/2, bottom-height, width, height, "F")
		if labelEvery := int(math.Ceil(8 / slot)); i%labelEvery == 0 {
			d.Text(centre-d.GetStringWidth(shortLabel(r, row))/2, bottom+3.5, d.text(shortLabel(r, row)))
		}
	}
	d.SetDrawColor(194, 194, 194)
	d.Line(pageMargin, bottom, pageMargin+pageWidth, bottom)
	d.SetY(bottom + 8)
}

func (d document) table(r Report) {
	widths := []float64{50, 38, 48, 38}
	header := func() {
		d.style("B", 9, 110)
		first := "Day"
		if r.IsMonthly {
			first = "Month"
		}
		for i, title := range []string{first, "Energy", "Highest power", "Est. earnings"} {
			d.CellFormat(widths[i], rowHeight, d.text(title), "B", 0, alignment(i), false, 0, "")
		}
		d.Ln(-1)
	}
	header()
	for _, row := range r.Rows {
		if d.GetY()+rowHeight > 297-pageMargin {
			d.AddPage()
			header()
		}
		label := row.Start.Format(dayFormat)
		if r.IsMonthly {
			label = row.Start.Format("January 2006")
		}
		if row.IncompleteDays > 0 {
			label += " *"
		}
		d.SetDrawColor(231, 231, 231)
		d.style("", 9, 25)
		for i, cell := range []string{label, kilowattHours(row.EnergyWh), watts(row.PeakPowerW), euros(row.Earnings)} {
			d.CellFormat(widths[i], rowHeight, d.text(cell), "B", 0, alignment(i), false, 0, "")
		}
		d.Ln(-1)
	}
	d.Ln(3)
}

func (d document) notes(r Report) {
	d.style("", 8, 110)
	notes := []string{"Earnings are estimates from the inverter's own measurements. Official payments use the certified meter, which may differ slightly."}
	if r.IncompleteDays > 0 {
		notes = append(notes, fmt.Sprintf("* Readings are missing on %d of %d days, so real production may be higher.", r.IncompleteDays, len(r.Days)))
	}
	if r.Earnings.UnpricedDays > 0 {
		notes = append(notes, fmt.Sprintf("No price is set for %d days. Their earnings are not included.", r.Earnings.UnpricedDays))
	}
	for _, note := range notes {
		d.MultiCell(0, 4, d.text(note), "", "L", false)
	}
}

func alignment(column int) string {
	if column == 0 {
		return "L"
	}
	return "R"
}

func unit(r Report) string {
	if r.IsMonthly {
		return "month"
	}
	return "day"
}

func shortLabel(r Report, row Row) string {
	if r.IsMonthly {
		return row.Start.Format("Jan")
	}
	return row.Start.Format("2/1")
}

func kilowattHours(wattHours float64) string { return decimal(wattHours/1000, 2) + " kWh" }

func watts(value *float64) string {
	if value == nil {
		return "–"
	}
	return decimal(*value, 0) + " W"
}

func euros(m Money) string {
	if m.Euros == 0 && m.UnpricedDays > 0 {
		return "no price set"
	}
	return "€ " + decimal(m.Euros, 2)
}
