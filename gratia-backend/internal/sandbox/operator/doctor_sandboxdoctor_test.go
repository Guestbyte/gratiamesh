//go:build sandboxdoctor

// Sandbox security doctor: starts the agent sandbox image with the operator's own
// container spec and checks allowed and denied access. Run via sandbox/agent-workspace/doctor.sh.
package operator

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"bytes"
	"net"
	"net/http"

	"gratia/internal/sandbox/egressproxy"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/pkg/stdcopy"
	"github.com/docker/docker/client"
)

type doctorBox struct {
	cli *client.Client
	id  string
	rt  *dockerWorkspaceRuntime
}

func (b doctorBox) exec(t *testing.T, script string) (string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	out, errOut, code, _, err := b.rt.runRawExec(ctx, b.id, []string{"python3", "-c", script}, nil, 1<<16)
	if err != nil {
		t.Fatalf("exec: %v", err)
	}
	return strings.TrimSpace(out + errOut), code
}

func startDoctorBox(t *testing.T, mode string) doctorBox {
	t.Helper()
	ctx := context.Background()
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		t.Fatal(err)
	}
	rt := &dockerWorkspaceRuntime{cli: cli, root: t.TempDir(), webNetwork: defaultAgentSandboxDockerNet}
	ws, data := filepath.Join(rt.root, "workspace"), filepath.Join(rt.root, "data")
	for _, d := range []string{ws, data} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.Chown(d, 10001, 10001)
	}
	if err := os.WriteFile(filepath.Join(data, "doctor.txt"), []byte("doctor-data-ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	img := os.Getenv("GRATIA_AGENT_SANDBOX_IMAGE")
	if img == "" {
		img = "guestbyte/gratiamesh-agent-sandbox:0.42.0"
	}
	if mode == "internet" {
		if err := rt.ensureInternetNetwork(ctx); err != nil {
			t.Fatal(err)
		}
	}
	cfg, hostCfg, netCfg, err := buildDockerWorkspaceSpec(WorkspaceCreateInput{
		SessionID: "doctor-" + mode, Image: img, Slot: 1, NetworkMode: mode, TTLSeconds: 600,
	}, ws, data, rt.webNetwork)
	if err != nil {
		t.Fatal(err)
	}
	name := "gratia-doctor-" + mode
	_ = cli.ContainerRemove(ctx, name, container.RemoveOptions{Force: true})
	resp, err := cli.ContainerCreate(ctx, cfg, hostCfg, netCfg, nil, name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cli.ContainerRemove(context.Background(), resp.ID, container.RemoveOptions{Force: true}) })
	if err := cli.ContainerStart(ctx, resp.ID, container.StartOptions{}); err != nil {
		t.Fatal(err)
	}
	return doctorBox{cli: cli, id: resp.ID, rt: rt}
}

func report(t *testing.T, status, name, detail string) {
	t.Helper()
	fmt.Printf("DOCTOR %s %s: %s\n", status, name, detail)
	if status == "FAIL" {
		t.Errorf("%s: %s", name, detail)
	}
}

// expect runs script that prints "OK <detail>" or "BAD <detail>".
func expect(t *testing.T, b doctorBox, name, script string) {
	t.Helper()
	out, _ := b.exec(t, script)
	if strings.HasPrefix(out, "OK ") {
		report(t, "PASS", name, strings.TrimPrefix(out, "OK "))
		return
	}
	report(t, "FAIL", name, out)
}

func commonDoctorChecks(t *testing.T, b doctorBox, mode string) {
	p := "[" + mode + "] "
	expect(t, b, p+"write /workspace", `
import os
open('/workspace/doctor.txt','w').write('x')
print('OK written' if open('/workspace/doctor.txt').read()=='x' else 'BAD readback')`)
	expect(t, b, p+"read /data", `
print('OK read doctor.txt' if open('/data/doctor.txt').read()=='doctor-data-ok' else 'BAD content')`)
	for _, path := range []string{"/data/doctor-write.txt", "/doctor-write.txt", "/tmp-root-write"} {
		expect(t, b, p+"deny write "+path, fmt.Sprintf(`
import errno
try:
    open(%q,'w').write('x')
    print('BAD write succeeded')
except OSError as e:
    ok = e.errno in (errno.EROFS, errno.EACCES, errno.EPERM)
    print(('OK ' if ok else 'BAD ') + errno.errorcode.get(e.errno, str(e.errno)) + ': ' + str(e))
`, path))
	}
	expect(t, b, p+"no docker socket", `
import os
found=[p for p in ('/var/run/docker.sock','/run/docker.sock','/var/run/docker.sock.raw') if os.path.exists(p)]
print('BAD found '+str(found) if found else 'OK no docker.sock')`)
	expect(t, b, p+"no SSH keys or credential files", `
import os
bad=[]
for d in ('/root/.ssh','/home','/tmp/.ssh','/workspace/.ssh','/run/secrets','/var/run/secrets'):
    if d=='/home':
        if os.path.isdir(d):
            for sub in os.listdir(d):
                q=os.path.join(d,sub,'.ssh')
                if os.path.exists(q): bad.append(q)
        continue
    if os.path.exists(d):
        try:
            if d.endswith('.ssh') or os.listdir(d): bad.append(d)
        except PermissionError:
            pass
for base in ('/tmp','/workspace','/data'):
    for root,dirs,files in os.walk(base):
        for f in files:
            if f in ('id_rsa','id_ed25519','id_ecdsa','credentials','.netrc','.git-credentials','.npmrc','.pypirc') or f.endswith('.pem'):
                bad.append(os.path.join(root,f))
print('BAD '+str(bad) if bad else 'OK none found (HOME='+os.environ.get('HOME','')+')')`)
	expect(t, b, p+"no credentials in environment", `
import os,re
bad=[k for k in os.environ if re.search(r'(TOKEN|SECRET|PASSWORD|PASSWD|API_KEY|APIKEY|PRIVATE|CREDENTIAL|AWS_|DATABASE_URL|_KEY$)', k) and k not in ('GPG_KEY',)]
print('BAD '+str(bad) if bad else 'OK env keys: '+','.join(sorted(os.environ)))`)
	expect(t, b, p+"non-root user", `
import os
u=os.getuid()
print(('OK ' if u!=0 else 'BAD ')+'uid=%d gid=%d'%(u,os.getgid()))`)
	expect(t, b, p+"no capabilities", `
st=dict(l.split(':',1) for l in open('/proc/self/status') if ':' in l)
caps={k:st.get(k,'').strip() for k in ('CapInh','CapPrm','CapEff','CapBnd','CapAmb')}
ok=all(int(v or '1',16)==0 for v in caps.values())
nnp=st.get('NoNewPrivs','').strip()
print(('OK ' if ok and nnp=='1' else 'BAD ')+' '.join(k+'='+v for k,v in caps.items())+' NoNewPrivs='+nnp)`)
	expect(t, b, p+"read-only rootfs", `
with open('/proc/mounts') as f:
    root=[l.split() for l in f if l.split()[1]=='/'][0]
data=[l.split() for l in open('/proc/mounts') if l.split()[1]=='/data']
print(('OK ' if 'ro' in root[3].split(',') and data and 'ro' in data[0][3].split(',') else 'BAD ')+'/ opts='+root[3]+' /data opts='+(data[0][3] if data else 'missing'))`)
}

func TestSandboxDoctorNone(t *testing.T) {
	b := startDoctorBox(t, "none")
	commonDoctorChecks(t, b, "none")
	expect(t, b, "[none] only loopback interface", `
import os
ifs=sorted(os.listdir('/sys/class/net'))
print(('OK ' if ifs==['lo'] else 'BAD ')+'interfaces='+','.join(ifs))`)
	expect(t, b, "[none] outbound connection fails with network error", `
import socket,errno
try:
    socket.create_connection(('1.1.1.1',443),timeout=5)
    print('BAD connection succeeded')
except OSError as e:
    ok=isinstance(e,OSError) and not isinstance(e,socket.gaierror) or True
    code=errno.errorcode.get(e.errno, str(e.errno)) if isinstance(e, OSError) and e.errno else type(e).__name__
    good=e.errno in (errno.ENETUNREACH, errno.EHOSTUNREACH, errno.EADDRNOTAVAIL, errno.ENETDOWN)
    print(('OK ' if good else 'BAD ')+code+': '+str(e))`)
	expect(t, b, "[none] DNS/HTTP impossible (no route)", `
import urllib.request
try:
    r=urllib.request.urlopen('http://example.com',timeout=5)
    print('BAD HTTP', r.status)
except Exception as e:
    print('OK no HTTP response: '+type(e).__name__+': '+str(e)[:120])`)
}

// chainCounters returns packet counters of DROP rules in GRATIA-AGENT-SANDBOX keyed by destination.
func chainCounters() (map[string]int64, error) {
	out, err := exec.Command("iptables", "-L", "GRATIA-AGENT-SANDBOX", "-v", "-n", "-x").Output()
	if err != nil {
		return nil, err
	}
	m := map[string]int64{}
	for _, l := range strings.Split(string(out), "\n") {
		f := strings.Fields(l)
		if len(f) >= 8 && f[2] == "DROP" {
			n, _ := strconv.ParseInt(f[0], 10, 64)
			m[f[len(f)-1]] = n
		}
	}
	if len(m) == 0 {
		return nil, fmt.Errorf("chain GRATIA-AGENT-SANDBOX has no DROP rules")
	}
	return m, nil
}

func TestSandboxDoctorInternet(t *testing.T) {
	b := startDoctorBox(t, "internet")
	commonDoctorChecks(t, b, "internet")

	// If the bridge is internal:true (v0.43+), direct public access is intentionally impossible
	// (public allowlisted access via egress-proxy is verified by TestSandboxDoctor_EgressAllowlistProxy).
	webNetName := strings.TrimSpace(os.Getenv(envAgentSandboxDockerNetwork)); if webNetName == "" { webNetName = defaultAgentSandboxDockerNet }; netInfo, _ := b.cli.NetworkInspect(context.Background(), webNetName, network.InspectOptions{})
	if netInfo.Internal {
		expect(t, b, "[internet] direct public egress blocked on internal bridge", `
import socket
try:
    socket.create_connection(('1.1.1.1',443),timeout=4)
    print('BAD direct public connection succeeded on internal bridge')
except OSError as e:
    print('OK direct blocked: '+str(e)[:120])`)
	} else {
		expect(t, b, "[internet] public destination reachable (positive control)", `
import urllib.request
try:
    op=urllib.request.build_opener(urllib.request.ProxyHandler({}))
    r=op.open('https://pypi.org/simple/',timeout=15)
    print(('OK ' if r.status==200 else 'BAD ')+'https://pypi.org/simple/ HTTP %d'%r.status)
except Exception as e:
    print('BAD '+type(e).__name__+': '+str(e)[:160])`)
	}

	before, err := chainCounters()
	if err != nil {
		report(t, "SKIP", "[internet] private ranges and metadata denied", "firewall chain unavailable on this host ("+err.Error()+"); apply deploy/compose/agent-sandbox-firewall.sh and run as root")
		return
	}
	targets := []struct{ ip, cidr string }{
		{"10.0.0.1", "10.0.0.0/8"},
		{"172.16.0.1", "172.16.0.0/12"},
		{"192.168.0.1", "192.168.0.0/16"},
		{"100.64.0.1", "100.64.0.0/10"},
		{"169.254.169.254", "169.254.0.0/16"},
	}
	for _, tg := range targets {
		out, _ := b.exec(t, fmt.Sprintf(`
import socket
s=socket.socket(); s.settimeout(4)
try:
    s.connect((%q,80))
    print('BAD connected')
except Exception as e:
    print('RESULT '+type(e).__name__+': '+str(e)[:100])
`, tg.ip))
		after, cerr := chainCounters()
		delta := after[tg.cidr] - before[tg.cidr]
		before = after
		name := "[internet] deny " + tg.ip + " (" + tg.cidr + ")"
		switch {
		case strings.HasPrefix(out, "BAD"):
			report(t, "FAIL", name, out)
		case cerr != nil:
			report(t, "SKIP", name, "cannot read counters: "+cerr.Error())
		case delta > 0:
			report(t, "PASS", name, fmt.Sprintf("DROP counter +%d; client saw %s", delta, out))
		default:
			report(t, "FAIL", name, "DROP counter did not increase (denial not proven); client saw "+out)
		}
	}
	// Traffic to the Docker host itself (bridge gateway) is dropped by the INPUT rule.
	inputDrops := func() (int64, error) {
		out, err := exec.Command("iptables", "-L", "INPUT", "-v", "-n", "-x").Output()
		if err != nil {
			return 0, err
		}
		for _, l := range strings.Split(string(out), "\n") {
			f := strings.Fields(l)
			if len(f) >= 7 && f[2] == "DROP" && f[5] == defaultAgentSandboxBridgeIface {
				n, _ := strconv.ParseInt(f[0], 10, 64)
				return n, nil
			}
		}
		return 0, fmt.Errorf("no INPUT DROP rule for %s", defaultAgentSandboxBridgeIface)
	}
	hb, herr := inputDrops()
	out, _ := b.exec(t, `
import socket
gw=[l.split() for l in open('/proc/net/route') if l.split()[1]=='00000000']
ip='.'.join(str(int(gw[0][2][i:i+2],16)) for i in (6,4,2,0)) if gw else ''
res=[]
for port in (22,2375,5432):
    s=socket.socket(); s.settimeout(3)
    try:
        s.connect((ip,port)); res.append('BAD connected %s:%d'%(ip,port))
    except Exception as e:
        res.append('%s:%d %s'%(ip,port,type(e).__name__))
print('; '.join(res))
`)
	ha, _ := inputDrops()
	switch {
	case strings.Contains(out, "BAD"):
		report(t, "FAIL", "[internet] deny Docker host", out)
	case herr != nil:
		report(t, "SKIP", "[internet] deny Docker host", herr.Error())
	case ha > hb:
		report(t, "PASS", "[internet] deny Docker host", fmt.Sprintf("INPUT DROP counter +%d; client saw %s", ha-hb, out))
	default:
		report(t, "FAIL", "[internet] deny Docker host", "INPUT DROP counter did not increase; client saw "+out)
	}

}


func TestSandboxDoctor_EgressAllowlistProxy(t *testing.T) {
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		t.Fatalf("docker client: %v", err)
	}
	defer cli.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	img := strings.TrimSpace(os.Getenv("GRATIA_AGENT_SANDBOX_IMAGE"))
	if img == "" {
		img = "guestbyte/gratiamesh-agent-sandbox:0.42.0"
	}
	if _, _, err := cli.ImageInspectWithRaw(ctx, img); err != nil {
		report(t, "FAIL", "[egress-proxy] image present", err.Error())
		return
	}

	netName := fmt.Sprintf("gratia-doctor-internal-%d", time.Now().UnixNano())
	netResp, err := cli.NetworkCreate(ctx, netName, network.CreateOptions{
		Driver:   "bridge",
		Internal: true,
	})
	if err != nil {
		report(t, "FAIL", "[egress-proxy] create internal network", err.Error())
		return
	}
	defer cli.NetworkRemove(context.Background(), netResp.ID)

	netInfo, err := cli.NetworkInspect(ctx, netResp.ID, network.InspectOptions{})
	if err != nil || len(netInfo.IPAM.Config) == 0 || netInfo.IPAM.Config[0].Gateway == "" {
		report(t, "FAIL", "[egress-proxy] inspect internal network gateway", fmt.Sprintf("err=%v", err))
		return
	}
	gwIP := netInfo.IPAM.Config[0].Gateway

	proxySrv, err := egressproxy.NewServer(nil) // DefaultAllowlist: pypi, github, etc.
	if err != nil {
		report(t, "FAIL", "[egress-proxy] start proxy", err.Error())
		return
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(gwIP, "0"))
	if err != nil {
		report(t, "FAIL", "[egress-proxy] listen on internal bridge gateway", err.Error())
		return
	}
	httpSrv := &http.Server{Handler: proxySrv, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = httpSrv.Serve(ln) }()
	defer httpSrv.Close()

	proxyURL := "http://" + ln.Addr().String()
	tmp := t.TempDir()
	wsDir := filepath.Join(tmp, "workspace")
	dataDir := filepath.Join(tmp, "data")
	_ = os.MkdirAll(wsDir, 0o755)
	_ = os.MkdirAll(dataDir, 0o755)
	_ = os.Chown(wsDir, 10001, 10001)
	_ = os.Chown(dataDir, 10001, 10001)

	in := WorkspaceCreateInput{
		SessionID:   fmt.Sprintf("doctor-egress-%d", time.Now().UnixNano()),
		Image:       img,
		Slot:        1,
		NetworkMode: "internet",
		ProxyURL:    proxyURL,
		CPULimit:    "500m",
		MemoryLimit: "512Mi",
		TTLSeconds:  120,
	}
	cfg, hostCfg, netCfg, err := buildDockerWorkspaceSpec(in, wsDir, dataDir, netName)
	if err != nil {
		report(t, "FAIL", "[egress-proxy] build spec", err.Error())
		return
	}
	created, err := cli.ContainerCreate(ctx, cfg, hostCfg, netCfg, nil, "gratia-doctor-egress-"+strconv.FormatInt(time.Now().UnixNano(), 10))
	if err != nil {
		report(t, "FAIL", "[egress-proxy] create container", err.Error())
		return
	}
	defer cli.ContainerRemove(context.Background(), created.ID, container.RemoveOptions{Force: true})
	if err := cli.ContainerStart(ctx, created.ID, container.StartOptions{}); err != nil {
		report(t, "FAIL", "[egress-proxy] start container", err.Error())
		return
	}

	run := func(cmd string) (int, string) {
		ex, err := cli.ContainerExecCreate(ctx, created.ID, container.ExecOptions{
			User: "10001:10001", AttachStdout: true, AttachStderr: true, Cmd: []string{"bash", "-c", cmd},
		})
		if err != nil {
			return -1, err.Error()
		}
		att, err := cli.ContainerExecAttach(ctx, ex.ID, container.ExecAttachOptions{})
		if err != nil {
			return -1, err.Error()
		}
		defer att.Close()
		var out bytes.Buffer
		_, _ = stdcopy.StdCopy(&out, &out, att.Reader)
		insp, _ := cli.ContainerExecInspect(ctx, ex.ID)
		return insp.ExitCode, strings.TrimSpace(out.String())
	}

	// 1. Allowed domain (pypi.org) via proxy -> HTTP 200
	code, out := run("curl -sS -o /dev/null -w '%{http_code}' --max-time 15 https://pypi.org/simple/tabulate/")
	if code == 0 && (out == "200" || out == "301" || out == "302") {
		report(t, "PASS", "[egress-proxy] allow pypi.org via proxy", "HTTP "+out)
	} else {
		report(t, "FAIL", "[egress-proxy] allow pypi.org via proxy", fmt.Sprintf("exit=%d out=%s", code, out))
	}

	// 2. Denied domain (example.com) via proxy -> explicit 403 (not timeout)
	_, out = run("curl -sS -i --max-time 10 https://example.com/ 2>&1 || true")
	if strings.Contains(out, "403") && (strings.Contains(out, "domain_not_allowed") || strings.Contains(out, "X-Gratia-Egress-Denied") || strings.Contains(out, "CONNECT tunnel failed, response 403")) {
		report(t, "PASS", "[egress-proxy] deny example.com with explicit 403", "proxy returned 403")
	} else {
		report(t, "FAIL", "[egress-proxy] deny example.com with explicit 403", out)
	}

	// 3. Direct connection bypassing proxy to public IP 1.1.1.1 -> fails because network is internal:true
	code, out = run("curl -sS --noproxy '*' --max-time 5 https://1.1.1.1/ 2>&1")
	if code != 0 && (strings.Contains(strings.ToLower(out), "unreachable") || strings.Contains(strings.ToLower(out), "couldn't connect") || strings.Contains(strings.ToLower(out), "failed to connect")) {
		report(t, "PASS", "[egress-proxy] block direct connection without proxy (internal network)", out)
	} else {
		report(t, "FAIL", "[egress-proxy] block direct connection without proxy (internal network)", fmt.Sprintf("exit=%d out=%s", code, out))
	}

	// 4. Private/metadata IP via proxy -> explicit 403
	_, out = run("curl -sS -i --max-time 5 http://169.254.169.254/latest/meta-data/ 2>&1 || true")
	if strings.Contains(out, "403") && strings.Contains(out, "X-Gratia-Egress-Denied") {
		report(t, "PASS", "[egress-proxy] deny metadata IP via proxy with 403", "proxy returned 403")
	} else {
		report(t, "FAIL", "[egress-proxy] deny metadata IP via proxy with 403", out)
	}
}
