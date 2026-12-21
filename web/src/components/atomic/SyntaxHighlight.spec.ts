import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';

import SyntaxHighlight from './SyntaxHighlight';

describe('syntaxHighlight', () => {
  it('highlights YAML with the Prism grammar', () => {
    const wrapper = mount(SyntaxHighlight, { props: { code: 'image: alpine' } });

    expect(wrapper.find('pre').classes()).toContain('language-yaml');
    expect(wrapper.find('.token.key').text()).toBe('image');
  });
});
