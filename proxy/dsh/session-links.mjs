// Load this plugin in the DSH Desktop profile to register sessions created
// through ACP with Desktop's own project registry. It never writes the
// workspace index directly.
import { constants } from 'node:fs';
import { lstat, mkdir, open, readdir, rename, unlink, writeFile } from 'node:fs/promises';
import { homedir } from 'node:os';
import { isAbsolute, join } from 'node:path';

export const name = 'agma-desktop-session-links';
export const inject = ['workspaceRegistry'];

const requestName = /^[a-f0-9]{32}\.json$/;

async function privateDirectory(path) {
  await mkdir(path, { mode: 0o700, recursive: true });
  const info = await lstat(path);
  if (!info.isDirectory() || info.uid !== process.getuid() || (info.mode & 0o077) !== 0) {
    throw new Error('Agma session link directory must be private');
  }
}

async function readRequest(path) {
  const file = await open(path, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK);
  try {
    const info = await file.stat();
    if (!info.isFile() || info.uid !== process.getuid() || (info.mode & 0o077) !== 0 || info.size > 8192) {
      return undefined;
    }
    const input = Buffer.alloc(8193);
    const { bytesRead } = await file.read(input, 0, input.length, 0);
    if (bytesRead > 8192) return undefined;
    try {
      return JSON.parse(input.toString('utf8', 0, bytesRead));
    } catch {
      return undefined;
    }
  } finally {
    await file.close();
  }
}

export function apply(ctx) {
  const root = join(process.env.DSH_HOME || join(homedir(), '.dsh'), 'agma-session-links');
  let disposed = false;
  let working = false;
  let reportedError = false;
  let announced = false;

  async function registerSessions() {
    if (disposed || working) return;
    working = true;
    try {
      await privateDirectory(root);
      if (!announced) {
        const marker = join(root, `.ready-${process.pid}-${Date.now()}`);
        await writeFile(marker, '{"version":1}\n', { mode: 0o600, flag: 'wx' });
        await rename(marker, join(root, 'ready.json'));
        announced = true;
      }
      const pending = (await readdir(root)).filter(name => requestName.test(name)).slice(0, 128);
      for (const entry of pending) {
        if (disposed) break;
        const path = join(root, entry);
        try {
          const request = await readRequest(path);
          if (!request || typeof request.cwd !== 'string' || !isAbsolute(request.cwd)) continue;
          if (request.op === 'create_project') {
            if (typeof request.title !== 'string' || !request.title || [...request.title].length > 160 ||
                /\p{Cc}/u.test(request.title) || isAbsolute(request.title)) continue;
            await ctx.workspaceRegistry.create(request.cwd, request.title);
          } else if (!request.op && typeof request.id === 'string' && request.id && request.id.length <= 256) {
            const project = await ctx.workspaceRegistry.resolveByPath(request.cwd);
            if (!project) continue;
            await project.attachSession(request.id);
          } else {
            continue;
          }
          await unlink(path);
        } catch (error) {
          // The ACP process may not have published its header yet.
          // Leave the request in place until the native registry accepts it.
          if (error?.code === 'ENOENT') continue;
        }
      }
      reportedError = false;
    } catch {
      if (!reportedError) ctx.logger.warn('Agma could not open the private session link queue');
      reportedError = true;
    } finally {
      working = false;
    }
  }

  const ticker = setInterval(() => { void registerSessions(); }, 2000);
  ticker.unref();
  void registerSessions();
  ctx.effect(() => () => {
    disposed = true;
    clearInterval(ticker);
  });
}
