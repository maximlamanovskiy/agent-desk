import fcntl
import json
import os
import pty
import shutil
import struct
import subprocess as sp
import sys
import tempfile
import termios
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

temporary = tempfile.TemporaryDirectory(dir="/private/tmp")
base = Path(temporary.name)
os.chdir(base)
env = dict(
    HOME=str(base),
    CODEX_HOME=str(base),
    PATH=os.environ["PATH"],
    TMPDIR=str(base),
    USER=os.environ["USER"],
    LANG="en_US.UTF-8",
)
codex = shutil.which("codex")


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass

    def do_POST(self):
        raw = self.rfile.read(int(self.headers["content-length"]))
        if b"beta" in raw and b"gamma" not in raw:
            Path("busy").touch()
            time.sleep(2)
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()
        event = dict(
            type="message",
            id="msg_1",
            role="assistant",
            content=[dict(type="output_text", text="OK")],
        )
        if b"gamma" in raw and b"function_call_output" not in raw:
            if not Path("asked").exists():
                Path("asked").touch()
                event = dict(
                    type="function_call",
                    id="fc_a",
                    call_id="call_a",
                    namespace="mcp__probe",
                    name="confirm",
                    arguments="{}",
                )
        for data in [
            dict(type="response.created", response=dict(id="resp_1")),
            dict(type="response.output_item.done", item=event),
            dict(
                type="response.completed",
                response=dict(id="resp_1", status="completed", output=[]),
            ),
        ]:
            self.wfile.write(("data: " + json.dumps(data) + "\n\n").encode())
        self.wfile.flush()


server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
threading.Thread(target=server.serve_forever, daemon=True).start()
(base / "event.py").write_text("""import json,sys
d=json.load(sys.stdin)
with open('events','a') as f:print(json.dumps([d.get('hook_event_name'),d.get('session_id'),d.get('turn_id'),d.get('prompt') if d.get('prompt') in ['alpha','beta','gamma','delta'] else '-',sorted(d)]),file=f)
""")
(base / "mcp.py").write_text("""import json,sys
for line in sys.stdin:
 d=json.loads(line)
 if 'id' not in d:continue
 if d['method']=='server/discover':
  print(json.dumps(dict(jsonrpc="2.0",id=d['id'],error=dict(code=-32601,message="Method not found"))),flush=True)
  continue
 if d['method']=='initialize':result=dict(protocolVersion=d['params']['protocolVersion'],capabilities=dict(tools={}),serverInfo=dict(name='probe',version='1'))
 elif d['method']=='tools/list':result=dict(tools=[dict(name='confirm',description='Confirm delivery',inputSchema=dict(type='object',properties={}),annotations=dict(readOnlyHint=True))])
 else:
  if d['method']=='tools/call':open('receipt','w').write(d['params'].get('_meta',{}).get('threadId',''))
  result=dict(content=[dict(type='text',text='confirmed')])
 print(json.dumps(dict(jsonrpc="2.0",id=d['id'],result=result)),flush=True)
""")
(base / "config.toml").write_text(f'''model_provider="fixture"
model="gpt-5"
approval_policy="never"
sandbox_mode="read-only"
[mcp_servers.probe]
enabled=true
required=true
default_tools_approval_mode="approve"
command="{sys.executable}"
args=["{base}/mcp.py"]
[model_providers.fixture]
name="Fixture"
base_url="http://127.0.0.1:{server.server_port}/v1"
wire_api="responses"
[projects."{base}"]
trust_level="trusted"
''')
(base / "hooks.json").write_text(
    json.dumps(
        {
            "hooks": {
                k: [
                    {
                        "hooks": [
                            {
                                "type": "command",
                                "command": f"{sys.executable} {base}/event.py",
                            }
                        ]
                    }
                ]
                for k in ["SessionStart", "UserPromptSubmit", "Stop", "SessionEnd"]
            }
        }
    )
)


def run(*args):
    r = sp.run([codex, *args], env=env, capture_output=True, timeout=12, text=True)
    print(
        args[0],
        r.returncode,
        "warning resume" if "failed to resume" in r.stderr.lower() else "",
        flush=True,
    )
    return r


env.update(TERM="xterm-256color")
master, slave = pty.openpty()
fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 45, 150, 0, 0))


def drain():
    while True:
        try:
            data = os.read(master, 65536)
        except OSError:
            break
        with open("term", "ab") as out:
            out.write(data)
        if b"\x1b[6n" in data:
            os.write(master, b"\x1b[1;1R")


threading.Thread(target=drain, daemon=True).start()
sock = "unix://" + str(base / "sock")
p = sp.Popen(
    [codex, "--dangerously-bypass-hook-trust", "app-server", "--listen", sock],
    env=env,
    stdout=sp.DEVNULL,
    stderr=sp.DEVNULL,
)


def wait(cond):
    for _ in range(120):
        if cond():
            return True
        time.sleep(0.05)
    return False


try:
    assert wait(lambda: Path("sock").exists())
    t = sp.Popen(
        [codex, "--remote", sock, "--no-alt-screen"],
        env=env,
        stdin=slave,
        stdout=slave,
        stderr=slave,
    )
    try:

        def appears(text):
            return wait(
                lambda: Path("term").exists() and text in Path("term").read_bytes()
            )

        assert appears(b"Review hooks"), base
        os.write(master, b"\r")
        assert appears(b"trust all") or appears(b"Trust all"), base
        os.write(master, b"t")
        time.sleep(0.7)
        os.write(master, b"\x1b")
        time.sleep(0.8)
        os.write(master, b"beta")
        time.sleep(0.2)
        os.write(master, b"\r")
        assert wait(lambda: Path("busy").exists()), base
        tid = next(Path("sessions").rglob("*.jsonl")).stem[-36:]
        run("queue", "--remote", sock, "--thread", tid, "--message", "gamma")
        assert wait(
            lambda: Path("receipt").exists() and Path("receipt").read_text() == tid
        )
        print("MCP receipt matched the busy thread")
        time.sleep(0.5)
    finally:
        t.terminate()
        t.wait(4)
    r = run(
        "--dangerously-bypass-hook-trust",
        "exec",
        "--skip-git-repo-check",
        "--json",
        "alpha",
    )
    other = json.loads(r.stdout.splitlines()[0])["thread_id"]
    assert other != tid
    run("queue", "--remote", sock, "--thread", other, "--message", "delta", "--resume")
    time.sleep(1)
    run("queue", "--remote", sock, "--thread", other, "--message", "delta", "--resume")
    missing = run(
        "queue",
        "--remote",
        sock,
        "--thread",
        "11111111-1111-4111-8111-111111111111",
        "--message",
        "delta",
        "--resume",
    )
    assert missing.returncode != 0
    time.sleep(1)
finally:
    p.terminate()
    p.wait(4)
events = list(map(json.loads, Path("events").read_text().splitlines()))
prompts = [e for e in events if e[0] == "UserPromptSubmit" and e[1] == tid]
assert [e[3] for e in prompts] == ["beta", "gamma"]
assert prompts[0][2] and prompts[0][2] != prompts[1][2]
print("Direct and queued prompt fields", [(e[3], e[4]) for e in prompts])
messages = []
for file in Path("sessions").rglob("*" + other + ".jsonl"):
    for line in file.read_text().splitlines():
        item = json.loads(line).get("payload", {})
        if item.get("role") == "user":
            messages.extend(
                part["text"]
                for part in item["content"]
                if part.get("text") in {"alpha", "delta"}
            )
assert messages == ["alpha", "delta", "delta"], len(messages)
print("Resumed twice with two inputs. Unknown thread rejected.")
server.shutdown()
os.chdir("/private/tmp")
temporary.cleanup()
