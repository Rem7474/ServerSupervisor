import { mount, RouterLinkStub } from '@vue/test-utils'
import { expect, it } from 'vitest'
import PageHeader from './PageHeader.vue'

const header = (props: Record<string, unknown>) =>
  mount(PageHeader, { props: { title: 'demo-web', ...props }, global: { stubs: { RouterLink: RouterLinkStub } } })
const backLinks = (wrapper: ReturnType<typeof header>) =>
  wrapper.findAllComponents(RouterLinkStub).filter((link) => link.find('svg').exists())

it('leads back to the closest page of the path, not to the page itself', () => {
  const wrapper = header({
    crumbs: [{ label: 'Dashboard', to: '/' }, { label: 'Proxmox', to: '/proxmox' }, { label: 'pve-01', to: '/proxmox/nodes/1' }, { label: 'VM 101' }],
  })
  expect(backLinks(wrapper).map((link) => [link.text(), link.props('to')])).toEqual([['pve-01', '/proxmox/nodes/1']])
  expect(wrapper.get('.page-pretitle').text()).toMatch(/Dashboard.*Proxmox.*pve-01.*VM 101/s)
})

it('has no way back on a page of the main menu', () => {
  const wrapper = header({ crumbs: [{ label: 'Dashboard', to: '/' }, { label: 'Docker' }] })
  expect(backLinks(wrapper)).toHaveLength(0)
})
