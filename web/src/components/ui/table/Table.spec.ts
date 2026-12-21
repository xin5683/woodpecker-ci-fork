import { flushPromises, mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';

import Table from './Table.vue';

const rows = `
  <thead><tr><th>Name</th><th></th></tr></thead>
  <tbody>
    <tr><td>one</td><td>menu</td></tr>
    <tr><td colspan="2">nothing</td></tr>
  </tbody>`;

describe('table', () => {
  it('labels each cell with its column for the phone layout', async () => {
    const wrapper = mount(Table, { props: { stacked: true }, slots: { default: rows } });
    await flushPromises();

    expect(wrapper.find('table').classes()).toContain('stacked-table');
    const cells = wrapper.findAll('td');
    expect(cells[0].attributes('data-label')).toBe('Name');
    expect(cells[1].attributes('data-label')).toBe('');
    expect(cells[2].attributes('data-label')).toBeUndefined();
  });

  it('derives the phone roles of a table that names none', async () => {
    const wrapper = mount(Table, {
      props: { stacked: true },
      slots: {
        default: `
          <thead><tr><th></th><th>Name</th><th>Scope</th><th></th></tr></thead>
          <tbody><tr><td>check</td><td>one</td><td>repo</td><td>menu</td></tr></tbody>`,
      },
    });
    await flushPromises();

    expect(wrapper.findAll('td').map((cell) => cell.attributes('data-stacked'))).toEqual([
      'leading',
      'title',
      'meta',
      'trailing',
    ]);
  });

  it('keeps the roles a table names itself', async () => {
    const wrapper = mount(Table, {
      props: { stacked: true },
      slots: {
        default: `
          <thead><tr><th>Name</th><th>Owner</th></tr></thead>
          <tbody><tr><td data-stacked="meta">one</td><td data-stacked="title">two</td></tr></tbody>`,
      },
    });
    await flushPromises();

    expect(wrapper.findAll('td').map((cell) => cell.attributes('data-stacked'))).toEqual(['meta', 'title']);
  });

  it('leaves a plain table alone', async () => {
    const wrapper = mount(Table, { slots: { default: rows } });
    await flushPromises();

    expect(wrapper.find('table').classes()).not.toContain('stacked-table');
    expect(wrapper.find('td').attributes('data-label')).toBeUndefined();
  });
});
