package output

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/kubepulse/kubepulse/internal/quantity"
	"github.com/kubepulse/kubepulse/pkg/model"
)

type Printer struct {
	W      io.Writer
	Format string
	Color  bool
	Demo   bool
}

func New(format string, color bool) *Printer {
	if format == "" {
		format = "table"
	}
	fi, _ := os.Stdout.Stat()
	tty := fi != nil && fi.Mode()&os.ModeCharDevice != 0
	return &Printer{W: os.Stdout, Format: format, Color: color && tty && format != "json"}
}

func (p *Printer) banner() {
	if p.Demo {
		_, _ = fmt.Fprintln(p.W, "DEMO MODE: synthetic fixtures, not live cluster measurements")
	}
}

func (p *Printer) JSON(v any) error {
	if p.Demo {
		_, _ = fmt.Fprintln(os.Stderr, "DEMO MODE: synthetic fixtures, not live cluster measurements")
	}
	enc := json.NewEncoder(p.W)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func (p *Printer) Recommendations(recs []model.Recommendation) error {
	if p.Format == "json" {
		return p.JSON(recs)
	}
	p.banner()
	tw := tabwriter.NewWriter(p.W, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "WORKLOAD\tCONTAINER\tCPU REQ\tCPU REC\tMEM REQ\tMEM REC\tCONF\tRISK")
	for _, r := range recs {
		cpuReq := formatPtrCPU(r.CPU.CurrentRequest)
		cpuRec := formatPtrCPU(r.CPU.RecommendedRequest)
		if r.Withheld && r.CPU.RecommendedRequest == nil {
			cpuRec = "-"
		}
		memReq := formatPtrMem(r.Memory.CurrentRequest)
		memRec := formatPtrMem(r.Memory.RecommendedRequest)
		if r.Withheld && r.Memory.RecommendedRequest == nil {
			memRec = "-"
		}
		risk := string(r.Risk)
		if p.Color {
			risk = colorRisk(risk)
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			r.Workload.Name, r.Container, cpuReq, cpuRec, memReq, memRec, r.Confidence, risk)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	for _, r := range recs {
		if r.Withheld || len(r.WithheldReasons) > 0 {
			reason := strings.Join(r.WithheldReasons, "; ")
			if reason == "" {
				reason = "recommendation withheld because evidence is incomplete"
			}
			_, _ = fmt.Fprintf(p.W, "withheld %s/%s: %s\n", r.Workload.Name, r.Container, reason)
		}
	}
	if len(recs) == 0 {
		_, _ = fmt.Fprintln(p.W, "no recommendations")
	}
	return nil
}

func (p *Printer) Doctor(rep model.DoctorReport) error {
	if p.Format == "json" {
		return p.JSON(rep)
	}
	p.banner()
	for _, f := range rep.Findings {
		status := "FAIL"
		if f.Warning {
			status = "WARN"
		} else if f.OK {
			status = "OK"
		}
		_, _ = fmt.Fprintf(p.W, "%-4s  %-22s  %s\n", status, f.Name, f.Detail)
	}
	return nil
}

func formatPtrCPU(v *int64) string {
	if v == nil {
		return "-"
	}
	return quantity.FormatCPU(*v)
}

func formatPtrMem(v *int64) string {
	if v == nil {
		return "-"
	}
	return quantity.FormatMemory(*v)
}

func colorRisk(r string) string {
	switch r {
	case "HIGH":
		return "\033[31mHIGH\033[0m"
	case "MEDIUM":
		return "\033[33mMEDIUM\033[0m"
	case "LOW":
		return "\033[32mLOW\033[0m"
	default:
		return r
	}
}
