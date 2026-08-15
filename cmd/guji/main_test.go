package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"guji/internal/errs"
)

// runCLI runs one subcommand and hands back what it printed.
func runCLI(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := run(args, &out)
	return out.String(), err
}

// runOK runs one subcommand and insists that it went through.
func runOK(t *testing.T, args ...string) string {
	t.Helper()
	text, err := runCLI(t, args...)
	if err != nil {
		t.Fatalf("guji %s: %v", strings.Join(args, " "), err)
	}
	return text
}

// wantLines insists that every fragment shows up in the output.
func wantLines(t *testing.T, text string, fragments ...string) {
	t.Helper()
	for _, fragment := range fragments {
		if !strings.Contains(text, fragment) {
			t.Errorf("the output does not carry %q:\n%s", fragment, text)
		}
	}
}

func TestVersion(t *testing.T) {
	text := runOK(t, "version")
	if strings.TrimSpace(text) != version {
		t.Fatalf("version printed %q, want %q", strings.TrimSpace(text), version)
	}
}

func TestUsageWithoutArguments(t *testing.T) {
	text := runOK(t)
	wantLines(t, text, "usage: guji <command> [flags]", "overview", "plan", "ledger")
}

func TestHelp(t *testing.T) {
	for _, arg := range []string{"help", "-h", "--help"} {
		text := runOK(t, arg)
		if !strings.Contains(text, "usage: guji") {
			t.Errorf("guji %s printed no usage:\n%s", arg, text)
		}
	}
}

func TestUnknownCommand(t *testing.T) {
	text, err := runCLI(t, "restore")
	if err == nil {
		t.Fatal("an unknown command went through")
	}
	if !errors.Is(err, errs.BadRequest) {
		t.Errorf("an unknown command reported %v", err)
	}
	if got := exitCode(err); got != 2 {
		t.Errorf("the exit code of an unknown command = %d, want 2", got)
	}
	if !strings.Contains(text, "usage: guji") {
		t.Error("an unknown command printed no usage")
	}
}

func TestOverviewCommand(t *testing.T) {
	text := runOK(t, "overview")
	wantLines(t, text,
		"册数 7（封存 1），工单 3（在修 1，挂起 1，完成 1），已走工序 9 道，进度 50%",
		"工位 4 个（占用 0），补纸 7 种（在库 1484 张，已领 12 张）",
		"库房 3 个（超出温湿度范围 1）",
	)
	if lines := strings.Count(strings.TrimSpace(text), "\n") + 1; lines != 3 {
		t.Errorf("overview printed %d lines, want 3", lines)
	}
}

func TestVolumesCommand(t *testing.T) {
	text := runOK(t, "volumes")
	wantLines(t, text,
		"V-0001", "淳化阁帖残卷", "V-0007", "封存", "敦煌写经残片", "共 7 册",
	)
	if strings.Count(text, "可修") != 6 {
		t.Errorf("volumes printed %d volumes that may be worked on, want 6",
			strings.Count(text, "可修"))
	}
}

func TestVolumesCommandFiltered(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"volumes", "-grade", "light"}, "共 3 册"},
		{[]string{"volumes", "-grade", "medium"}, "共 2 册"},
		{[]string{"volumes", "-grade", "heavy"}, "共 2 册"},
		{[]string{"volumes", "-vault", "VA-A"}, "共 3 册"},
		{[]string{"volumes", "-vault", "VA-B"}, "共 2 册"},
		{[]string{"volumes", "-vault", "VA-Z"}, "共 0 册"},
		{[]string{"volumes", "-grade", "light", "-vault", "VA-C"}, "共 1 册"},
	}
	for _, tc := range cases {
		text := runOK(t, tc.args...)
		if !strings.Contains(text, tc.want) {
			t.Errorf("guji %s does not carry %q:\n%s",
				strings.Join(tc.args, " "), tc.want, text)
		}
	}
}

func TestPapersCommand(t *testing.T) {
	text := runOK(t, "papers")
	wantLines(t, text,
		"P-MA-08", "薄麻纸", "在库 388", "已领 12", "P-ZH-15", "告急",
	)
	if got := strings.Count(text, "告急"); got != 1 {
		t.Errorf("papers flagged %d shelves as running low, want 1", got)
	}
	if lines := len(strings.Split(strings.TrimSpace(text), "\n")); lines != 7 {
		t.Errorf("papers printed %d lines, want 7", lines)
	}
}

func TestBenchesCommand(t *testing.T) {
	text := runOK(t, "benches")
	wantLines(t, text,
		"B-01", "检视台", "检视/清理", "B-02", "脱酸台", "B-03", "补纸台", "B-04", "压平/装帧",
	)
	if got := strings.Count(text, "空闲"); got != 4 {
		t.Errorf("benches printed %d free benches, want 4", got)
	}
}

func TestVaultsCommand(t *testing.T) {
	text := runOK(t, "vaults")
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) != 3 {
		t.Fatalf("vaults printed %d lines, want 3:\n%s", len(lines), text)
	}
	// The store rooms outside their range come first.
	if !strings.HasPrefix(lines[0], "VA-C") || !strings.Contains(lines[0], "超范围") {
		t.Errorf("the first line = %q", lines[0])
	}
	wantLines(t, lines[0], "23.5℃", "湿度 67%", "藏 2 册")
	if !strings.HasPrefix(lines[1], "VA-A") || !strings.Contains(lines[1], "达标") {
		t.Errorf("the second line = %q", lines[1])
	}
	wantLines(t, lines[1], "18.5℃", "藏 3 册")
	if !strings.HasPrefix(lines[2], "VA-B") {
		t.Errorf("the third line = %q", lines[2])
	}
}

func TestTicketsCommand(t *testing.T) {
	text := runOK(t, "tickets")
	wantLines(t, text,
		"TK-0001", "V-0001", "open", "进度 33", "下一道 脱酸", "P-MA-12", "书口脆化，清理后待脱酸",
		"TK-0002", "on_hold", "进度 16", "等待皮纸到货",
		"TK-0003", "closed", "进度 100", "已完成",
		"共 3 张工单",
	)
}

func TestTicketsCommandFiltered(t *testing.T) {
	cases := []struct {
		state string
		want  string
	}{
		{"open", "共 1 张工单"},
		{"on_hold", "共 1 张工单"},
		{"closed", "共 1 张工单"},
		{"scrapped", "共 0 张工单"},
	}
	for _, tc := range cases {
		text := runOK(t, "tickets", "-state", tc.state)
		if !strings.Contains(text, tc.want) {
			t.Errorf("guji tickets -state %s does not carry %q:\n%s", tc.state, tc.want, text)
		}
	}
}

func TestPlanCommand(t *testing.T) {
	text := runOK(t, "plan")
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) != 5 {
		t.Fatalf("plan printed %d lines, want 5:\n%s", len(lines), text)
	}
	wantLines(t, lines[0], "TK-0001", "V-0001", "工序 4 道", "用纸 10 张", "工时 205 分钟")
	wantLines(t, lines[1], "1.", "脱酸", "B-02", "用纸 0", "工时 40 分钟")
	wantLines(t, lines[2], "2.", "补纸", "B-03", "用纸 10", "工时 70 分钟")
	wantLines(t, lines[3], "3.", "压平", "B-04", "工时 35 分钟")
	wantLines(t, lines[4], "4.", "装帧", "B-04", "工时 60 分钟")
}

func TestPlanCommandOfAnotherTicket(t *testing.T) {
	text := runOK(t, "plan", "-ticket", "TK-0002")
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) != 6 {
		t.Fatalf("the worksheet printed %d lines, want 6:\n%s", len(lines), text)
	}
	wantLines(t, lines[0], "TK-0002", "V-0003", "工序 5 道", "用纸 18 张", "工时 280 分钟")
	wantLines(t, lines[1], "清理", "B-01", "工时 55 分钟")
	wantLines(t, lines[3], "补纸", "B-03", "用纸 18", "工时 75 分钟")
}

func TestPlanCommandOfAFinishedTicket(t *testing.T) {
	text := runOK(t, "plan", "-ticket", "TK-0003")
	wantLines(t, text, "TK-0003", "V-0002", "工序 0 道", "用纸 0 张", "工时 0 分钟")
	if lines := len(strings.Split(strings.TrimSpace(text), "\n")); lines != 1 {
		t.Errorf("the worksheet of a finished ticket printed %d lines, want 1:\n%s", lines, text)
	}
}

func TestPlanCommandOfAMissingTicket(t *testing.T) {
	_, err := runCLI(t, "plan", "-ticket", "TK-9999")
	if err == nil {
		t.Fatal("the worksheet of a ticket that does not exist went through")
	}
	if !errors.Is(err, errs.TicketNotFound) {
		t.Errorf("the failure = %v", err)
	}
	if got := exitCode(err); got != 1 {
		t.Errorf("the exit code = %d, want 1", got)
	}
}

func TestQueueCommand(t *testing.T) {
	text := runOK(t, "queue")
	wantLines(t, text, "TK-0001", "V-0001", "已走 2 道", "下一道 脱酸", "共 1 张在修工单")
	if lines := len(strings.Split(strings.TrimSpace(text), "\n")); lines != 2 {
		t.Errorf("queue printed %d lines, want 2:\n%s", lines, text)
	}
}

func TestLedgerCommand(t *testing.T) {
	text := runOK(t, "ledger")
	wantLines(t, text,
		"P-MA-08", "薄麻纸", "领用 1", "12   张", "108", "工单 1 张",
		"补纸", "12 张",
		"合计：领用 1 次，12 张，108 克，涉及 1 种纸、1 张工单",
	)
}

func TestLedgerCommandFiltered(t *testing.T) {
	text := runOK(t, "ledger", "-ticket", "TK-0003")
	wantLines(t, text, "P-MA-08", "合计：领用 1 次，12 张，108 克，涉及 1 种纸、1 张工单")

	empty := runOK(t, "ledger", "-ticket", "TK-0001")
	wantLines(t, empty, "合计：领用 0 次，0 张，0 克，涉及 0 种纸、0 张工单")
	if strings.Contains(empty, "P-MA-08") {
		t.Errorf("the ledger of TK-0001 carries a draw:\n%s", empty)
	}
}

func TestBadFlag(t *testing.T) {
	for _, args := range [][]string{
		{"volumes", "-nope"},
		{"tickets", "-nope"},
		{"plan", "-nope"},
		{"ledger", "-nope"},
		{"overview", "-nope"},
		{"papers", "-nope"},
		{"benches", "-nope"},
		{"vaults", "-nope"},
		{"queue", "-nope"},
		{"serve", "-nope"},
	} {
		_, err := runCLI(t, args...)
		if err == nil {
			t.Errorf("guji %s went through", strings.Join(args, " "))
			continue
		}
		if !errors.Is(err, errs.BadRequest) {
			t.Errorf("guji %s reported %v", strings.Join(args, " "), err)
		}
		if got := exitCode(err); got != 2 {
			t.Errorf("guji %s exits with %d, want 2", strings.Join(args, " "), got)
		}
	}
}

func TestExitCode(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"nothing went wrong", nil, 0},
		{"the workshop is busy", errs.New(errs.CodeBusy, "no bench free"), 4},
		{"the caller gave up", context.Canceled, 3},
		{"the deadline passed", context.DeadlineExceeded, 3},
		{"the request was bad", errs.New(errs.CodeBadRequest, "no such flag"), 2},
		{"a volume is missing", errs.New(errs.CodeVolumeNotFound, "V-9999"), 1},
		{"something else", errors.New("the bench collapsed"), 1},
	}
	for _, tc := range cases {
		if got := exitCode(tc.err); got != tc.want {
			t.Errorf("%s: exit code = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestExitCodeLooksThroughAWrap(t *testing.T) {
	wrapped := errs.Wrap(errs.CodeBusy, errs.New(errs.CodeBenchBusy, "B-02"), "run the batch")
	if got := exitCode(wrapped); got != 4 {
		t.Errorf("the exit code of a wrapped failure = %d, want 4", got)
	}
}

func TestNewApp(t *testing.T) {
	var out bytes.Buffer
	application, err := newApp(&out)
	if err != nil {
		t.Fatalf("build the application: %v", err)
	}
	if application.store == nil || application.ledger == nil ||
		application.workflow == nil || application.report == nil {
		t.Fatal("the application came back half wired")
	}
	if got := application.report.Overview().Volumes; got != 7 {
		t.Errorf("the application loaded %d volumes, want 7", got)
	}
}
