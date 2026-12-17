# Reporting a security issue

Email Ronny Roethof at [security@roethof.net](mailto:security@roethof.net)
in Dutch or English about vulnerabilities in Ansible UI.
For a deployment-specific incident, contact the operator of that installation.
Please keep vulnerability details out of public issues and pull requests
until we have discussed disclosure.

## Coordinated disclosure

Follow the principles of [coordinated vulnerability disclosure](https://www.ncsc.nl/cvd-beleid).
Only test systems you own or have explicit permission to test. Stop once you
can demonstrate the issue. Avoid accessing other people's data, interrupting
service or leaving changes behind. If you see sensitive data, report where
you found it without sending the data itself.

## What to include

- The affected commit or version and how you deployed Ansible UI.
- The permissions needed to reproduce the issue and the expected behaviour.
- The smallest example that shows the problem on an installation you control.
- The impact you observed and any workaround you have tested.

Use sample data. Remove passwords, tokens, private keys, inventory details
and personal information from logs and screenshots. If the report involves
sensitive material, email a short summary first so we can arrange a suitable
way to share the details.

## What happens next

I review reports personally. I may ask for more information to reproduce
the problem. If I confirm it, I will discuss a fix or workaround and the
timing of public disclosure with you. Let me know if you would like credit
or prefer to remain anonymous. I cannot guarantee a response or resolution date.

For installation guidance, see [operating Ansible UI](BEST_PRACTICES.md#operating-ansible-ui).
