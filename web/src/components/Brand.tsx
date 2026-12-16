const logo = new URL("../assets/ansible.svg", import.meta.url).href;

export function AnsibleMark({ size = 32 }: { size?: number }) {
  return <img src={logo} width={size} height={size} className="shrink-0" alt="" />;
}
