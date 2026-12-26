import { execFileSync } from 'node:child_process';
import { join, resolve } from 'node:path';
import type { E2EConfig } from 'e2e';
import { web } from '@e2e-dev/web';
import { gateway } from 'ai';

// KOGGE Chat drives a real transmitter, using the settings and logbook in the
// user's profile. Tests must never see those: each run gets an empty profile
// of its own, which means default settings, no transceiver and no callsign.
const profile = join(resolve('.e2e/app-home'), '{port}');

// Build here and start the binary itself instead of `go run`: on Windows the
// runner only stops the process it started, so `go run` would leave the server
// behind after every run. Go's build cache makes the repeat builds quick.
const server = resolve('.e2e/app', process.platform === 'win32' ? 'kogge-chat.exe' : 'kogge-chat');
execFileSync('go', ['build', '-o', server, '.'], { stdio: ['ignore', 'ignore', 'inherit'] });

export default {
  // The Vercel AI Gateway serves the model id and reads AI_GATEWAY_API_KEY, or the OIDC token of a linked Vercel project.
  agents: {
    default: {
      model: gateway('openai/gpt-6-luna-fast'),
      system: 'You are a thorough QA agent. Verify every outcome.',
    },
  },
  targets: [{
    engine: web(),
    app: {
      // Port 0: every run gets its own free port, passed on as {port}.
      url: 'http://127.0.0.1:0',
      command: {
        executable: server,
        args: ['-nowindow', '-port', '{port}'],
        env: {
          PORT: '{port}',
          HOME: profile,
          USERPROFILE: profile,
          APPDATA: profile,
          LOCALAPPDATA: profile,
          XDG_CONFIG_HOME: profile,
        },
      },
    },
  }],
} satisfies E2EConfig;
