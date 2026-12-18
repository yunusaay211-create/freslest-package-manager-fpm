// Node 24 integration harness. All publishers, keys and stores are disposable.
// It accepts local directories only. There is no live-store URL parameter.
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { createServer } from "node:http";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { mkdtempSync, rmSync, writeFileSync, cpSync, readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { pathToFileURL, fileURLToPath } from "node:url";
import { Readable } from "node:stream";

const [cli, os, parser, site] = process.argv.slice(2).map(arg => resolve(arg));
assert(cli && os && parser, "node tests/integration.mjs FPM OS_ROOT OS_PARSER [SITE_ROOT]");
const load = (dir, path) => import(pathToFileURL(join(dir, path)));
const root = mkdtempSync(join(tmpdir(), "fpm-test-"));
const project = join(root, "hello-freslest");
cpSync(fileURLToPath(new URL("../examples/hello-freslest/", import.meta.url)), project, {
    recursive: true,
    filter: name => !/[\\/](?:\.fpm|dist)$/.test(name)
});
const password = randomUUID();
const vm = process.env.FPM_TEST_VM === "1";
const artifact = "dist/hello-freslest.fpm";

async function run(bin, args, expected = 0, input = "") {
    const proc = spawn(bin, args, { cwd: project, env: { ...process.env, FPM_HOME: join(root, "cache") } });
    let log = "";
    proc.stdout.on("data", s => log += s);
    proc.stderr.on("data", s => log += s);
    proc.stdin.end(input);
    const [exit] = await once(proc, "close");
    assert(!log.includes(password), "secret in CLI output");
    assert.equal(exit, expected, log);
    return log;
}

async function exercise(mode, origin, username, rejection) {
    const args = ["publish", ...(vm?[artifact]:[]), "--mode", mode, "--user", username, "--store", origin, "--password-stdin"];
    const submit = (extra = [], exit = 0) => run(cli, [...args, ...extra], exit, password + "\n");
    assert.match(await submit(["--preview"]), /Preview accepted/);
    const call = path => fetch(origin + path);
    assert.equal((await (await call("/api/apps")).json()).total, 0);
    assert.match(await submit(), /Store confirmed hello-freslest v1/);
    assert.match(await submit([], 1), rejection);
    const files = [];
    for (const path of ["/v1/publisher.pub", "/v1/catalog", "/v1/packages/hello-freslest/1",
        "/v1/packages/hello-freslest/1/asset"]) {
        const response = await call(path);
        assert.equal(response.status, 200, path);
        const file = join(root, mode + "-" + files.length);
        writeFileSync(file, Buffer.from(await response.arrayBuffer()));
        files.push(file);
    }
    console.log(mode, (await run(parser, files)).trim());
}

async function standalone() {
    const { createStore } = await load(os, "fres3party/standalone/server.mjs");
    const store = createStore({ directory: join(root, "standalone") });
    try {
        const owner = await store.auth.setup(password);
        const origin = await store.start(0);
        await exercise("standalone", origin, owner.username, /HTTP 409/);
    } finally {
        await store.close();
    }
}

async function hosted() {
    const { default: worker } = await load(site, "worker/index.js");
    const { fixture } = await load(site, "tests/support.mjs");
    const publisher = await load(site, "web/publisher.js");
    const env = fixture();
    let origin;
    const server = createServer(async (req, res) => {
        const request = new Request(origin + req.url, {
            method: req.method, headers: req.headers,
            ...(req.method === "POST" ? { body: Readable.toWeb(req), duplex: "half" } : {})
        });
        const result = await worker.fetch(request, env);
        res.writeHead(result.status, Object.fromEntries(result.headers));
        res.end(Buffer.from(await result.arrayBuffer()));
    });
    server.listen(0, "127.0.0.1");
    await once(server, "listening");
    origin = "http://127.0.0.1:" + server.address().port;
    globalThis.location = new URL(origin);
    const http = globalThis.fetch;
    try {
        globalThis.fetch = (path, options) => {
            const headers = new Headers(options.headers);
            headers.set("Origin", origin);
            return http(origin + path, { ...options, headers });
        };
        await publisher.openPublisher("fpmtest", password, true);
        publisher.lock();
        globalThis.fetch = http;
        await exercise("hosted", origin, "fpmtest", /HTTP 409/);
        const config = join(project, "fpm.json");
        const meta = JSON.parse(readFileSync(config));
        writeFileSync(config, JSON.stringify({...meta, version: 2}));
        for (const action of ["build", "pack"]) await run(cli, [action]);
        assert.match(await run(cli, ["publish", ...(vm?[artifact]:[]), "--mode", "hosted", "--user", "fpmtest",
            "--store", origin, "--password-stdin"], 1, password + "\n"), /HTTP 429/);
        const account = await (await env.BUCKET.get("publisher-keys/v1/fpmtest")).json();
        const row = await env.BUCKET.get("publisher-devices/v1/" + account.id);
        assert.equal((await row.json()).length, 1, "temporary CLI sign-in still active");
    } finally {
        globalThis.fetch = http;
        server.close();
    }
}

try {
    if(vm){
        const child=spawn(cli,["init","runtime-app","--lang","cpp"],{cwd:root});
        assert.equal((await once(child,"close"))[0],0);
        const app=join(root,"runtime-app");
        const manifest=JSON.parse(readFileSync(join(app,"fpm.json")));
        manifest.id="hello-freslest";manifest.build.output=manifest.id;
        writeFileSync(join(app,"fpm.json"),JSON.stringify(manifest));
        cpSync(app,project,{recursive:true});
    }
    for (const action of ["install", "check", "build", "pack"]) await run(cli, [action]);
    await standalone();
    if (site) await hosted();
} finally {
    rmSync(root, { recursive: true, force: true });
}
