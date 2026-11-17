const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { Client } = require('@modelcontextprotocol/sdk/client/index.js');
const { InMemoryTransport } = require('@modelcontextprotocol/sdk/inMemory.js');
const { AidDistillerServer } = require('../dist/mcp-server-sdk.js');

// The calls below run the real aid binary the server runs, mcp-npm/bin/aid.
// Without one they skip (a checkout gets none: postinstall downloads it only for
// a release). The CI mcp job builds it and sets AID_MCP_REQUIRE_BINARY=1, so
// there a missing binary fails these tests (the server's "Could not start the aid
// binary" error) instead of skipping them.
const binary = path.join(__dirname, '..', 'bin', process.platform === 'win32' ? 'aid.exe' : 'aid');
const noBinary = fs.existsSync(binary) || process.env.AID_MCP_REQUIRE_BINARY === '1' ? false :
  `no aid binary at ${binary}; build one with CGO_ENABLED=1 CGO_CFLAGS="-O2 -w" go build -o mcp-npm/bin/aid ./cmd/aid`;

const DISTILL_TOOLS = ['distill_file', 'distill_directory', 'distill_with_dependencies'];

// The real server and SDK client in memory, with AID_ROOT set to root.
async function connected(root) {
  const previous = process.env.AID_ROOT;
  process.env.AID_ROOT = root;
  const [clientTransport, serverTransport] = InMemoryTransport.createLinkedPair();
  await new AidDistillerServer().server.connect(serverTransport);
  const client = new Client({ name: 'distill-output-test', version: '0' });
  await client.connect(clientTransport);
  return {
    client,
    async close() {
      await client.close();
      if (previous === undefined) delete process.env.AID_ROOT;
      else process.env.AID_ROOT = previous;
    },
  };
}

const textOf = (result) => result.content.map((c) => c.text).join('\n');

// A project with a Go file and a JS file whose only import resolves to nothing.
function project() {
  const root = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'aid-distill-')));
  fs.writeFileSync(path.join(root, 'main.go'), 'package main\n\n// Greet says hi.\nfunc Greet() string { return "hi" }\n');
  fs.writeFileSync(path.join(root, 'app.js'), "import { x } from './missing.js';\nexport function run() { return x; }\n");
  return root;
}

// The lines in front of the first <file block.
function headLines(text) {
  const at = text.indexOf('<file');
  assert.ok(at >= 0, `no <file block in ${JSON.stringify(text)}`);
  return text.slice(0, at).split('\n').filter((line) => line.trim() !== '');
}

test('the distill tools describe their result once, in tools/list', async () => {
  const { client, close } = await connected(os.tmpdir());
  try {
    const { tools } = await client.listTools();
    for (const name of DISTILL_TOOLS) {
      const tool = tools.find((t) => t.name === name);
      assert.match(tool.description, /RESULT: the code's outline, not compilable code/, name);
      assert.match(tool.description, /set include_implementation or expand when you need a function body/, name);
      // The advice names parameters the tool has.
      assert.ok('include_implementation' in tool.inputSchema.properties, name);
      assert.ok('expand' in tool.inputSchema.properties, name);
    }
    for (const tool of tools) {
      assert.doesNotMatch(tool.description, /show-ai-agent-instructions/, tool.name);
    }
  } finally {
    await close();
  }
});

test('a distill result has at most the summary line before the first block, without colour codes', { skip: noBinary }, async () => {
  const root = project();
  const { client, close } = await connected(root);
  try {
    for (const [name, args] of [['distill_file', { file_path: 'main.go' }], ['distill_directory', { directory_path: '.' }]]) {
      const text = textOf(await client.callTool({ name, arguments: args }));
      const head = headLines(text);
      assert.ok(head.length <= 1, `${name}: ${JSON.stringify(head)}`);
      assert.match(head[0] ?? '', /Distilled \d+ files? \[/, name);
      assert.doesNotMatch(text, /\u001b/, name);
      assert.doesNotMatch(text, /PROJECT ARCHITECTURE OVERVIEW/, name);
      assert.match(text, /func Greet\(\) string/, name);
    }
  } finally {
    await close();
  }
});

test("aid's Note lines still reach the agent, before the first block", { skip: noBinary }, async () => {
  const root = project();
  const { client, close } = await connected(root);
  try {
    const text = textOf(await client.callTool({ name: 'distill_with_dependencies', arguments: { file_path: 'app.js' } }));
    const head = headLines(text);
    const notes = head.filter((line) => /^(Note|Warning):/.test(line));
    assert.ok(notes.some((line) => line.startsWith('Note: --dependency-aware followed no imports')), JSON.stringify(head));
    assert.equal(head.length - notes.length, 1, `one summary line besides the notes: ${JSON.stringify(head)}`);
    assert.doesNotMatch(text, /\u001b/);
  } finally {
    await close();
  }
});

test("aid's error reaches the agent as a tool error, without colour codes or the CLI usage", { skip: noBinary }, async () => {
  const root = project();
  const { client, close } = await connected(root);
  try {
    // A distill tool and an AI-action tool: both go through the same error path.
    for (const [name, args] of [['distill_file', { file_path: 'missing.go' }], ['aid_hunt_bugs', { target_path: 'missing.go' }]]) {
      const result = await client.callTool({ name, arguments: args });
      assert.equal(result.isError, true, name);
      assert.equal(textOf(result), 'Error: path does not exist: missing.go', name);
    }
  } finally {
    await close();
  }
});
