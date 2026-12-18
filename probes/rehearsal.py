import contextlib
import http.cookiejar
import json
import os
from pathlib import Path
import socket
import sqlite3
import subprocess
import sys
import tempfile
import time
import urllib.parse
import urllib.request
import uuid

binary = Path(sys.argv[1]).resolve()


def client(profile, command):
    with socket.socket(socket.AF_UNIX) as conn:
        conn.settimeout(4)
        conn.connect(str(profile / "desk.sock"))
        conn.sendall(json.dumps(command).encode() + b"\n")
        reply = json.load(conn.makefile("rb"))
        assert not reply["Error"], reply["Error"]
        return reply["Result"]


def mcp(env, actor, tool, **fields):
    params = {"_meta": {"threadId": actor}, "name": tool, "arguments": fields}
    request = dict(jsonrpc="2.0", id=1, method="tools/call", params=params)
    out = subprocess.check_output([binary, "mcp"], env=env, input=json.dumps(request).encode()+b"\n", timeout=8)
    result = json.loads(out)["result"]
    assert not result["isError"], tool
    return json.loads(result["content"][0]["text"])


@contextlib.contextmanager
def run(profile):
    env = {"HOME": str(profile), "PATH": os.environ["PATH"], "AGENT_DESK_PROFILE": str(profile), "AGENT_DESK_LAUNCH":"dry"}
    process = subprocess.Popen([binary,"serve"], env=env)
    try:
        deadline = time.monotonic() + 30
        while time.monotonic() < deadline:
            if (profile/"desk.sock").exists():
                break
            assert process.poll() is None
            time.sleep(.05)
        else:
            raise TimeoutError("Agent Desk socket was not ready in 30 seconds")
        ticket = client(profile, {"Op": "ticket"})
        origin = ticket["origin"]
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
        headers = {"Origin": origin}
        def post(op, **fields):
            fields["requestId"] = str(uuid.uuid4())
            req = urllib.request.Request(origin+"/v1/actions/"+op,urllib.parse.urlencode(fields).encode(),headers)
            with opener.open(req,timeout=4) as res:
                return res.read().decode()
        def get(section):
            with opener.open(origin+"/v1/view/"+section,timeout=4) as res:
                return res.read().decode()
        req = urllib.request.Request(origin+"/v1/session",urllib.parse.urlencode({"code":ticket["code"]}).encode(),headers)
        with opener.open(req,timeout=4) as res:
            headers["X-CSRF-Token"]=res.headers["X-CSRF-Token"]
        yield env,post,get
    finally:
        process.terminate()
        process.wait(6)


def launch(profile, env, post, name):
    actor = str(uuid.uuid4())
    post("startDispatcher", cwd=profile, name=name)
    with contextlib.closing(sqlite3.connect(profile/"desk.sqlite3")) as db:
        for _ in range(60):
            row=db.execute("select id from desk_launches where name=? and detail='awaiting'",(name,)).fetchone()
            if row:
                break
            time.sleep(.05)
        assert row
        hook(env,actor,row[0])
    return actor


def hook(env,actor,launch_id=""):
    data = {"hook_event_name":"SessionStart","session_id":actor,"cwd":env["HOME"]}
    subprocess.run([binary,"hook"], input=json.dumps(data).encode(), env=dict(env,AGENT_DESK_LAUNCH_ID=launch_id),check=True,timeout=6)


def scenario(profile):
    worker=str(uuid.uuid4())
    with run(profile) as (env,post,get):
        dispatcher=launch(profile,env,post,"Thread")
        launch(profile,env,post,"Other")
        hook(env,worker)
        assert "Thread" in get("sessions")
        post("grant",dispatcherId=dispatcher,workerId=worker,assignmentId="a",mode="once")
        assignment=mcp(env,dispatcher,"create_assignment",taskId="t",assignmentId="a",workerId=worker,task="Build",criterion="screens",constraints="local")
        notice=mcp(env,worker,"pending")["messages"][0]
        mcp(env,worker,"acknowledge",messageId=notice["messageId"])
        for stage in ("delivered","working"):
            assignment=mcp(env,worker,"update_assignment",assignmentId="a",expectedRevision=assignment["revision"],status=stage,note=stage)
        card=mcp(env,worker,"publish_question",topicKey="t",questionKey="q",text="Include screenshots?",impact="blocking")
        fields=dict(questionId=card["questionId"],expectedRevision=card["revision"],text="No")
        post("draft",**fields,draftRevision=0)
        assert "Include screenshots?" in get("questions")
    with run(profile) as (env,post,get):
        assert "No" in get("questions")
        post("answer",**fields,draftRevision=1)
        message=mcp(env,worker,"check_answers")["answers"][0]
        mcp(env,worker,"resolve",questionId=message["questionId"],messageId=message["messageId"],decision="No screenshots",limitations="local",expectedRevision=message["revision"])
        assert "No screenshots" in get("history")
        assignment=mcp(env,worker,"amend_assignment",assignmentId="a",task="Build",criterion="no screenshots",constraints="local",note="change",expectedRevision=assignment["revision"])
        report=mcp(env,worker,"update_assignment",assignmentId="a",status="review",note="checked",expectedRevision=assignment["revision"])
        messages=mcp(env,dispatcher,"pending")["messages"]
        update=next(m for m in messages if m["subject"]=="amend")
        assert update["revision"]==assignment["revision"]
        mcp(env,dispatcher,"acknowledge",messageId=update["messageId"])
        assert any(m["state"]=="received" and m["messageId"]==update["messageId"] for m in mcp(env,worker,"receipts")["messages"])
        current=mcp(env,dispatcher,"list_assignments")["assignments"][0]
        assert current["criterion"]=="no screenshots" and current["revision"]==report["revision"]
        result=mcp(env,dispatcher,"review_assignment",assignmentId="a",decision="accepted",note="ok",expectedRevision=current["revision"])
        assert result==mcp(env,dispatcher,"review_assignment",assignmentId="a",decision="accepted",note="ok",expectedRevision=current["revision"])
        assert result["stage"]=="accepted"
        assert "no screenshots" in get("assignments")
        assert "Thread" in get("sessions")
        assert "settings" in get("settings")
    print("OK: 2 simulated dispatchers, 1 independent worker, HTTP + MCP, restart, draft, change, acceptance")


with tempfile.TemporaryDirectory() as tmp:
    scenario(Path(tmp))

