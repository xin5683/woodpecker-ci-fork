import { describe, expect, it } from 'vitest';

import type { Agent } from '~/lib/api/types';

import {
  agentAcceptsRestart,
  formatAgentCPU,
  formatAgentMemory,
  formatBytes,
  formatCPUQuota,
  formatHostOthers,
  formatMilliCPUs,
  getAgentCompatibility,
  getAgentStatusTone,
  getAgentStatusTitle,
  hasAgentResources,
} from './agent-utils';

// Identity translator: returns the key unchanged so we can assert on it.
const t = (key: string): string => key;

describe('retired agent status', () => {
  it('shows retirement instead of online, offline or disabled', () => {
    for (const no_schedule of [false, true]) {
      const agent = { retired: true, no_schedule, last_contact: Date.now() / 1000, workflow_polling_healthy: true };
      expect(getAgentStatusTone(agent)).toBe('off');
      expect(getAgentStatusTitle(agent, t)).toBe('admin.settings.agents.status.retired');
    }
  });
});

describe('formatBytes', () => {
  it('returns the unlimited translation when bytes is 0', () => {
    expect(formatBytes(0, t)).toBe('admin.settings.agents.unlimited');
  });

  it('formats bytes below 1 KB as B', () => {
    expect(formatBytes(512, t)).toBe('512 B');
  });

  it('formats kilobytes', () => {
    expect(formatBytes(2048, t)).toBe('2 KB');
  });

  it('formats gigabytes with 2 decimal places of precision', () => {
    // 3 GiB = 3 * 1024^3 = 3221225472
    expect(formatBytes(3 * 1024 ** 3, t)).toBe('3 GB');
  });

  it('rounds non-integer values to 2 decimals', () => {
    // 1.5 MB = 1.5 * 1024^2 = 1572864
    expect(formatBytes(1572864, t)).toBe('1.5 MB');
  });
});

describe('formatCPUQuota', () => {
  it('returns the unlimited translation when quota is 0', () => {
    expect(formatCPUQuota(0, t)).toBe('admin.settings.agents.unlimited');
  });

  it('formats one full core as "1"', () => {
    expect(formatCPUQuota(100000, t)).toBe('1');
  });

  it('formats two full cores as "2"', () => {
    expect(formatCPUQuota(200000, t)).toBe('2');
  });

  it('formats fractional cores below 1 in microseconds', () => {
    expect(formatCPUQuota(50000, t)).toBe('50000µs');
  });
});

function agentWith(fields: Partial<Agent>): Agent {
  return {
    backend: 'docker',
    limit_mem: 0,
    limit_cpu_quota: 0,
    host_cpus: 0,
    host_mem: 0,
    host_cpu_model: '',
    ...fields,
  } as Agent;
}

describe('formatAgentMemory', () => {
  it('pairs the per-workflow limit with the host total', () => {
    expect(formatAgentMemory(agentWith({ limit_mem: 4 * 1024 ** 3, host_mem: 64 * 1024 ** 3 }), t)).toBe(
      '4 GB / 64 GB',
    );
  });

  it('shows only the host total when no limit is set', () => {
    expect(formatAgentMemory(agentWith({ host_mem: 64 * 1024 ** 3 }), t)).toBe('64 GB');
  });

  it('falls back to the limit when the host total is unknown', () => {
    expect(formatAgentMemory(agentWith({ limit_mem: 4 * 1024 ** 3 }), t)).toBe('4 GB');
  });

  it('reports unlimited when neither value is known', () => {
    expect(formatAgentMemory(agentWith({}), t)).toBe('admin.settings.agents.unlimited');
  });
});

describe('formatAgentCPU', () => {
  it('pairs the per-workflow quota with the host core count', () => {
    expect(formatAgentCPU(agentWith({ limit_cpu_quota: 200000, host_cpus: 16 }), t)).toBe(
      '2 / 16 admin.settings.agents.cores',
    );
  });

  it('shows only the host core count when no quota is set', () => {
    expect(formatAgentCPU(agentWith({ host_cpus: 16 }), t)).toBe('16 admin.settings.agents.cores');
  });

  it('falls back to the quota when the host core count is unknown', () => {
    expect(formatAgentCPU(agentWith({ limit_cpu_quota: 200000 }), t)).toBe('2');
  });

  it('reports unlimited when neither value is known', () => {
    expect(formatAgentCPU(agentWith({}), t)).toBe('admin.settings.agents.unlimited');
  });
});

describe('hasAgentResources', () => {
  it('is true for docker agents without host values', () => {
    expect(hasAgentResources(agentWith({}))).toBe(true);
  });

  it('is true for non-docker agents that report host values', () => {
    expect(hasAgentResources(agentWith({ backend: 'local', host_cpus: 8 }))).toBe(true);
  });

  it('is false for backends that report nothing', () => {
    expect(hasAgentResources(agentWith({ backend: 'kubernetes' }))).toBe(false);
  });
});

describe('agentAcceptsRestart', () => {
  it('accepts agents that opted in, whatever the server default', () => {
    expect(agentAcceptsRestart({ remote_update: 'restart' }, false)).toBe(true);
  });
  it('follows the server default for agents that leave the mode unset', () => {
    expect(agentAcceptsRestart({ remote_update: 'default' }, false)).toBe(false);
    expect(agentAcceptsRestart({ remote_update: 'default' }, true)).toBe(true);
  });
  it('refuses agents that opted out and older agents', () => {
    expect(agentAcceptsRestart({ remote_update: 'off' }, true)).toBe(false);
    expect(agentAcceptsRestart({ remote_update: '' }, true)).toBe(false);
  });
});

describe('getAgentCompatibility', () => {
  const server = { version: 22, min_agent: 20 };

  it('has no release to compare with on a development server', () => {
    expect(getAgentCompatibility({ version: '6.12.0', protocol_version: 22 }, 'dev', server)).toBe('current');
    expect(getAgentCompatibility({ version: '6.12.0', protocol_version: 21 }, 'dev', server)).toBe('outdated');
  });

  it.each([
    { name: 'same release and protocol', version: '6.12.0', protocol: 22, want: 'current' },
    { name: 'newer agent protocol', version: '6.13.0', protocol: 23, want: 'release_differs' },
    { name: 'older protocol within range', version: '6.11.0', protocol: 21, want: 'outdated' },
    { name: 'protocol below the server minimum', version: '6.9.0', protocol: 19, want: 'incompatible' },
    { name: 'unknown protocol with a different release', version: '6.10.0', protocol: 0, want: 'release_differs' },
    { name: 'unknown protocol on the same release', version: '6.12.0', protocol: 0, want: 'current' },
  ])('$name', ({ version, protocol, want }) => {
    expect(getAgentCompatibility({ version, protocol_version: protocol }, '6.12.0', server)).toBe(want);
  });

  it('falls back to comparing releases when the server protocol is unknown', () => {
    expect(getAgentCompatibility({ version: '6.11.0', protocol_version: 19 }, '6.12.0', null)).toBe('release_differs');
  });
});

describe('formatMilliCPUs', () => {
  it('renders milli CPUs as cores', () => {
    expect(formatMilliCPUs(16000, t)).toBe('16 admin.settings.agents.cores');
    expect(formatMilliCPUs(1500, t)).toBe('1.5 admin.settings.agents.cores');
  });

  it('renders zero as unlimited', () => {
    expect(formatMilliCPUs(0, t)).toBe('admin.settings.agents.unlimited');
  });
});

describe('formatHostOthers', () => {
  it('sums the workflows and memory of the other agents', () => {
    const agent = agentWith({
      host_usage: [
        { instance: 'a', workflows: 1, mem: 4 * 1024 ** 3, milli_cpus: 0 },
        { instance: 'b', workflows: 1, mem: 4 * 1024 ** 3, milli_cpus: 0 },
      ],
    });
    expect(formatHostOthers(agent, t)).toBe('2 (8 GB)');
  });

  it('renders no usage as zero', () => {
    expect(formatHostOthers(agentWith({}), t)).toBe('0');
  });
});
