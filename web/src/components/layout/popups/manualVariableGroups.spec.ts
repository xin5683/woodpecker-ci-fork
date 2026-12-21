import type { ManualWorkflow } from '~/lib/api/types';
import { describe, expect, it } from 'vitest';
import { getSelectedWorkflowDefault, groupManualVariables, mismatchedPattern } from './manualVariableGroups';

function wf(name: string, variables: ManualWorkflow['variables']): ManualWorkflow {
  return { name, pipeline_name: name, has_manual: true, variables };
}

describe('groupManualVariables', () => {
  it('puts variables declared by 2+ selected workflows in the shared set, merged', () => {
    const workflows = [
      wf('build', [
        { name: 'DEPLOY_ENV', options: ['staging', 'prod'], default: 'staging', required: true },
        { name: 'LOG_LEVEL', options: ['info'] },
      ]),
      wf('deploy', [{ name: 'DEPLOY_ENV', options: ['prod'] }, { name: 'REPLICAS' }]),
    ];
    const g = groupManualVariables(workflows, new Set(['build', 'deploy']));
    expect(g.shared.map((v) => v.name)).toEqual(['DEPLOY_ENV']);
    expect(g.sharedSources.DEPLOY_ENV).toEqual(['build', 'deploy']);
    expect(g.shared[0].options).toEqual(['staging', 'prod']);
    expect(g.shared[0].default).toBe('staging');
    expect(g.shared[0].required).toBe(true);
  });

  it('deduplicates options when merging shared variables', () => {
    const workflows = [
      wf('build', [{ name: 'TIER', options: ['free', 'pro'] }]),
      wf('deploy', [{ name: 'TIER', options: ['pro', 'enterprise'] }]),
    ];
    const g = groupManualVariables(workflows, new Set(['build', 'deploy']));
    expect(g.shared[0].options).toEqual(['free', 'pro', 'enterprise']);
  });

  it('excludes shared names from per-workflow groups and omits empty groups', () => {
    const workflows = [
      wf('build', [{ name: 'DEPLOY_ENV' }, { name: 'LOG_LEVEL' }]),
      wf('deploy', [{ name: 'DEPLOY_ENV' }]),
    ];
    const g = groupManualVariables(workflows, new Set(['build', 'deploy']));
    expect(g.groups.map((gr) => gr.workflow)).toEqual(['build']);
    expect(g.groups[0].variables.map((v) => v.name)).toEqual(['LOG_LEVEL']);
  });

  it('only counts selected workflows', () => {
    const workflows = [wf('build', [{ name: 'DEPLOY_ENV' }]), wf('deploy', [{ name: 'DEPLOY_ENV' }])];
    const g = groupManualVariables(workflows, new Set(['build']));
    expect(g.shared).toEqual([]);
    expect(g.groups).toEqual([{ workflow: 'build', variables: [{ name: 'DEPLOY_ENV' }] }]);
  });

  it('returns a deduped union in `all`', () => {
    const workflows = [
      wf('build', [{ name: 'A' }, { name: 'SHARED' }]),
      wf('deploy', [{ name: 'B' }, { name: 'SHARED' }]),
    ];
    const g = groupManualVariables(workflows, new Set(['build', 'deploy']));
    expect(g.all.map((v) => v.name).toSorted()).toEqual(['A', 'B', 'SHARED']);
  });

  it('merges shared vars first-non-empty: empty default/description falls through', () => {
    const workflows = [
      wf('build', [{ name: 'X', default: '', description: '' }]),
      wf('deploy', [{ name: 'X', default: 'prod', description: 'env' }]),
    ];
    const g = groupManualVariables(workflows, new Set(['build', 'deploy']));
    expect(g.shared).toHaveLength(1);
    expect(g.shared[0].default).toBe('prod');
    expect(g.shared[0].description).toBe('env');
  });

  it('keeps the pattern of each workflow when merging shared variables', () => {
    const workflows = [
      wf('build', [{ name: 'TAG', pattern: '[a-z0-9.]+' }]),
      wf('deploy', [{ name: 'TAG', pattern: 'v.*' }]),
      wf('test', [{ name: 'TAG', pattern: 'v.*' }]),
    ];
    const g = groupManualVariables(workflows, new Set(['build', 'deploy', 'test']));
    expect(g.shared[0].patterns).toEqual(['[a-z0-9.]+', 'v.*']);
    expect(mismatchedPattern(g.shared[0], 'v1.0')).toBeUndefined();
    expect(mismatchedPattern(g.shared[0], '1.0')).toBe('v.*');
    expect(mismatchedPattern(g.shared[0], 'vX')).toBe('[a-z0-9.]+');
  });

  it('empty selection yields empty result', () => {
    const g = groupManualVariables([wf('build', [{ name: 'A' }])], new Set());
    expect(g.all).toEqual([]);
    expect(g.groups).toEqual([]);
    expect(g.shared).toEqual([]);
  });
});

describe('getSelectedWorkflowDefault', () => {
  it('selects all for an explicit none/all workflow gate', () => {
    expect(
      getSelectedWorkflowDefault({
        name: 'weekly_audit_missing',
        default: 'none',
        options: ['none', 'all', 'alpine-324-amd64'],
      }),
    ).toBe('all');
  });

  it('preserves ordinary defaults', () => {
    expect(getSelectedWorkflowDefault({ name: 'target', default: 'amd64', options: ['amd64', 'arm64'] })).toBe('amd64');
  });

  it('preserves none when the variable has no all option', () => {
    expect(getSelectedWorkflowDefault({ name: 'target', default: 'none', options: ['none', 'amd64'] })).toBe('none');
  });
});

describe('mismatchedPattern', () => {
  const version = { name: 'VERSION', pattern: String.raw`v\d+\.\d+` };

  it('accepts a value that matches the whole pattern', () => {
    expect(mismatchedPattern(version, 'v1.2')).toBeUndefined();
  });

  it('rejects a partial match', () => {
    expect(mismatchedPattern(version, 'v1.2-rc')).toBe(version.pattern);
    expect(mismatchedPattern(version, 'xv1.2')).toBe(version.pattern);
  });

  it('does not check an empty value', () => {
    expect(mismatchedPattern(version, '')).toBeUndefined();
  });

  it('does not check a variable without a pattern', () => {
    expect(mismatchedPattern({ name: 'NOTE' }, 'anything')).toBeUndefined();
  });

  it('keeps an unbalanced pattern from escaping the anchors', () => {
    // The server rejects this pattern; the form leaves the error to it.
    expect(mismatchedPattern({ name: 'X', pattern: 'a)|(b' }, 'zzz')).toBeUndefined();
  });

  it('leaves a pattern the browser cannot compile to the server', () => {
    expect(mismatchedPattern({ name: 'X', pattern: '(?i)abc' }, 'ABC')).toBeUndefined();
  });
});
