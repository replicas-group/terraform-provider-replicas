import { expect, test } from 'bun:test';
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

test.skipIf(process.env.RUN_TERRAFORM_ACCEPTANCE !== '1')('Terraform lifecycle against local Replicas', async () => {
  const endpoint = process.env.REPLICAS_ENDPOINT ?? '';
  if (!['localhost', '127.0.0.1'].includes(new URL(endpoint).hostname)) throw new Error('Use a local API endpoint');
  if (!process.env.REPLICAS_API_KEY) throw new Error('Set a temporary local REPLICAS_API_KEY');
  const directory = await mkdtemp(join(tmpdir(), 'replicas-terraform-'));
  const created = new Set<string>();
  const automations = new Set<string>();
  async function api(path: string, method = 'GET', body?: unknown, expected = 200) {
    const response = await fetch(`${endpoint}/v1${path}`, {
      method, headers: { Authorization: `Bearer ${process.env.REPLICAS_API_KEY}`, 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    const result = await response.json();
    expect(response.status).toBe(expected);
    return result;
  }
  async function run(args: string[], code = 0) {
    const child = Bun.spawn([process.env.TERRAFORM_PATH ?? 'terraform', ...args, '-no-color'], {
      cwd: directory, env: { ...process.env, TF_IN_AUTOMATION: '1' }, stdout: 'pipe', stderr: 'pipe',
    });
    const [out, err, exit] = await Promise.all([new Response(child.stdout).text(), new Response(child.stderr).text(), child.exited]);
    if (exit !== code) throw new Error(`terraform ${args.join(' ')} returned ${exit}:\n${out}\n${err}`);
    return out + err;
  }
  async function configure(config: unknown, parent?: string, name = 'Terraform acceptance QA') {
    await writeFile(join(directory, 'main.tf'), `
terraform {
 required_providers { replicas = { source = "replicas-group/replicas" } }
}
provider "replicas" {}
resource "replicas_environment" "test" {
 name = ${JSON.stringify(name)}
 ${parent ? `source_environment_id = ${JSON.stringify(parent)}` : ''}
 configuration = ${JSON.stringify(JSON.stringify(config))}
}
`);
  }
  async function state(type = 'replicas_environment') {
    const value = JSON.parse(await readFile(join(directory, 'terraform.tfstate'), 'utf8'));
    const attributes = value.resources?.find((resource: { type: string }) => resource.type === type)?.instances?.[0]?.attributes;
    if (attributes?.id) (type === 'replicas_automation' ? automations : created).add(attributes.id);
    return attributes;
  }
  const config = {
    files: { '~/.terraform-declared': { content: 'explicitly-declared-content' } },
    variables: { APP_MODE: 'terraform-1' }, gpu: false, mobileTesting: false,
    memory: { read: true, write: false }, systemPrompt: 'Terraform acceptance test',
    mcps: { memory: { transport: 'stdio', config: { command: 'echo', env: { MODE: 'declared-literal', APP_REF: { env: 'APP_MODE' } } } } },
  };
  try {
    await configure(config);
    await run(['validate']);
    await run(['apply', '-auto-approve']);
    const first = await state();
    expect(first.in_sync).toBe(true);
    const environment = (await api(`/environments/${first.id}`)).environment;
    expect(environment.gpu_enabled).toBe(false);
    expect(environment.memory_write_enabled).toBe(false);
    expect((await api(`/environments/${first.id}/config-source/definition`)).environment.variables.APP_MODE).toBe('terraform-1');
    expect(await run(['plan', '-detailed-exitcode'])).toContain('No changes.');

    config.variables.APP_MODE = 'terraform-2';
    await configure(config, undefined, 'Terraform acceptance updated');
    await run(['apply', '-auto-approve']);
    expect((await state()).id).toBe(first.id);
    expect(await run(['plan', '-detailed-exitcode'])).toContain('No changes.');

    const file = { filename: 'terraform.tf', environment: { variables: { APP_MODE: 'external-edit' } } };
    const preview = (await api(`/environments/${first.id}/config-source/preview`, 'POST', { file })).preview;
    await api(`/environments/${first.id}/config-source`, 'POST', { file, fingerprint: preview.fingerprint });
    const drift = await run(['plan', '-out=drift.tfplan']);
    expect(drift).toContain('external-edit');
    expect(drift).toContain('terraform-2');
    await run(['apply', 'drift.tfplan']);
    expect(await run(['plan', '-detailed-exitcode'])).toContain('No changes.');

    config.variables.APP_MODE = 'terraform-3';
    await configure(config);
    await run(['plan', '-out=stale.tfplan']);
    await api(`/environments/${first.id}`, 'PATCH', { description: 'Concurrent edit' });
    await run(['apply', 'stale.tfplan']);
    await run(['apply', '-auto-approve']);
    const reviewed = (await api(`/environments/${first.id}/config-source/preview`, 'POST', { file })).preview;
    await api(`/environments/${first.id}`, 'PATCH', { description: 'Edit between preview and apply' });
    await api(`/environments/${first.id}/config-source`, 'POST', { file, fingerprint: reviewed.fingerprint }, 409);

    await run(['state', 'rm', 'replicas_environment.test']);
    await run(['import', 'replicas_environment.test', first.id]);
    const reimported = JSON.parse((await state()).configuration);
    expect(reimported.variables.APP_MODE).toBe('terraform-3');
    expect(reimported.requiredSecrets).not.toContain('APP_MODE');
    expect(reimported.files['~/.terraform-declared'].content).toBe('explicitly-declared-content');
    expect(reimported.mcps.memory.config.env.APP_REF).toEqual({ env: 'APP_MODE' });
    await run(['apply', '-auto-approve']);
    expect(await run(['plan', '-detailed-exitcode'])).toContain('No changes.');

    await api(`/environments/${first.id}`, 'DELETE');
    await run(['apply', '-auto-approve']);
    const recreated = await state();
    expect(recreated.id).not.toBe(first.id);

    const parent = (await api('/environments', 'POST', { name: `Terraform acceptance parent ${crypto.randomUUID()}` }, 201)).environment.id;
    created.add(parent);
    await api(`/environments/${parent}/variables`, 'POST', { key: 'TF_PARENT_SECRET', value: 'local-secret-not-in-state', sensitive: true }, 201);
    await configure({ ...config, inheritRepositories: true, requiredSecrets: ['TF_PARENT_SECRET'] }, parent);
    expect(await run(['plan', '-out=replace.tfplan'])).toContain('must be replaced');
    await run(['apply', 'replace.tfplan']);
    const fork = await state();
    expect(fork.id).not.toBe(recreated.id);
    expect((await api(`/environments/${fork.id}`)).environment.source_environment_id).toBe(parent);
    expect(await readFile(join(directory, 'terraform.tfstate'), 'utf8')).not.toContain('local-secret-not-in-state');
    await api(`/environments/${fork.id}`, 'PATCH', { archived: true });
    await run(['destroy', '-auto-approve']);

    await configure({ requiredSecrets: ['TERRAFORM_ACCEPTANCE_MISSING'] });
    expect(await run(['apply', '-auto-approve'], 1)).toContain('TERRAFORM_ACCEPTANCE_MISSING');
    const partial = await state();
    expect(partial.id).toBeTruthy();
    await api(`/environments/${partial.id}/variables`, 'POST', { key: 'TERRAFORM_ACCEPTANCE_MISSING', value: 'local-recovered-secret', sensitive: true }, 201);
    await run(['untaint', 'replicas_environment.test']);
    await run(['apply', '-auto-approve']);
    expect((await state()).id).toBe(partial.id);
    expect(await readFile(join(directory, 'terraform.tfstate'), 'utf8')).not.toContain('local-recovered-secret');
    await run(['destroy', '-auto-approve']);

    const uiName = `Terraform UI import ${crypto.randomUUID()}`;
    const connectedRepository = (await api('/repositories')).repositories[0];
    expect(connectedRepository).toBeDefined();
    const ui = (await api('/environments', 'POST', { name: uiName, repository_ids: [connectedRepository.id], system_prompt: 'Keep the existing UI instructions' }, 201)).environment;
    created.add(ui.id);
    await api(`/environments/${ui.id}`, 'PATCH', { gpu_enabled: false, memory_write_enabled: false });
    await api(`/environments/${ui.id}/variables`, 'POST', { key: 'UI_MODE', value: 'existing' }, 201);
    await api(`/environments/${ui.id}/variables`, 'POST', { key: 'UI_TOKEN', value: 'never-export-sensitive-token', sensitive: true }, 201);
    await api(`/environments/${ui.id}/files`, 'POST', { path: '~/.private-test', name: 'Private test', content: 'never-export-file-contents' }, 201);
    await api(`/environments/${ui.id}/mcps`, 'POST', { name: 'private', transport: 'stdio', config: { command: 'echo', env: { TOKEN: 'never-export-mcp-literal' } } }, 201);
    await api(`/environments/${ui.id}/mcps`, 'POST', { name: 'reference', transport: 'stdio', config: { command: 'echo', envFrom: { TOKEN: { env: 'UI_TOKEN' } } } }, 201);
    await api(`/environments/${ui.id}/skills`, 'POST', { name: 'UI skill', slug: 'ui-skill', source: 'vercel-labs/agent-skills' }, 201);
    await api(`/environments/${ui.id}/warm-hooks/save`, 'POST', { content: 'echo existing-warm' }, 201);
    await api(`/environments/${ui.id}/start-hooks/save`, 'POST', { content: 'echo existing-start' }, 201);
    const exported = await api(`/environments/${ui.id}/config-source/export`);
    expect(exported.environment.repositories).toEqual([connectedRepository.name]);
    expect(exported.environment.variables).toEqual({ UI_MODE: 'existing' });
    expect(exported.environment.requiredSecrets).toContain('UI_TOKEN');
    expect(exported.environment.mcps.reference.config.env.TOKEN).toEqual({ env: 'UI_TOKEN' });
    expect(exported.warnings.length).toBe(2);
    expect(JSON.stringify(exported)).not.toContain('never-export-');
    expect((await api(`/environments/${ui.id}/config-source`)).source).toBeNull();
    const emptyFile = { filename: 'adopt-empty.json', environment: { requiredSecrets: ['UI_MODE'] } };
    const emptyPreview = (await api(`/environments/${ui.id}/config-source/preview`, 'POST', { file: emptyFile })).preview;
    await api(`/environments/${ui.id}/config-source`, 'POST', { file: emptyFile, fingerprint: emptyPreview.fingerprint });
    await writeFile(join(directory, 'main.tf'), `
terraform {
 required_providers { replicas = { source = "replicas-group/replicas" } }
}
provider "replicas" {}
import {
 to = replicas_environment.test
 id = "${ui.id}"
}
`);
    const generatedPlan = await run(['plan', '-generate-config-out=generated.tf']);
    expect(generatedPlan).toContain('1 to import');
    const generated = await readFile(join(directory, 'generated.tf'), 'utf8');
    expect(generated).toContain(connectedRepository.name);
    expect(generated).not.toContain(connectedRepository.id);
    expect(generated).toContain('UI_MODE');
    expect(generated).not.toContain('never-export-');
    expect(generated).toContain('UI_TOKEN');
    expect(generated).toContain('existing-start');
    await run(['plan', '-out=generated.tfplan']);
    await run(['apply', 'generated.tfplan']);
    expect((await state()).id).toBe(ui.id);
    expect(await run(['plan', '-detailed-exitcode'])).toContain('No changes.');
    const adopted = (await api(`/environments/${ui.id}`)).environment;
    expect(adopted.system_prompt).toBe('Keep the existing UI instructions');
    expect(adopted.repository_ids).toEqual([connectedRepository.id]);
    expect((await api(`/environments/${ui.id}/config-source/definition`)).environment.skills['ui-skill'].name).toBe('UI skill');
    expect(adopted.gpu_enabled).toBe(false);
    expect(adopted.memory_write_enabled).toBe(false);
    expect(JSON.stringify(await api(`/environments/${ui.id}/files`))).toContain('never-export-file-contents');
    expect(JSON.stringify(await api(`/environments/${ui.id}/mcps`))).toContain('private');
    expect(await readFile(join(directory, 'terraform.tfstate'), 'utf8')).not.toContain('never-export-');
    const inherited = (await api('/environments', 'POST', { name: `Terraform inherited export ${crypto.randomUUID()}`, source_environment_id: ui.id }, 201)).environment;
    created.add(inherited.id);
    const inheritedExport = (await api(`/environments/${inherited.id}/config-source/export`)).environment;
    expect(inheritedExport.inheritRepositories).toBe(true);
    expect(inheritedExport.repositories).toBeUndefined();
    expect(inheritedExport.variables).toEqual({});
    expect(inheritedExport.systemPrompt).toBeUndefined();
    await api(`/environments/${inherited.id}`, 'DELETE');
    await run(['destroy', '-auto-approve']);
    await rm(join(directory, 'generated.tf'));

    const automationEnvironment = (await api('/environments', 'POST', { name: `Terraform automation ${crypto.randomUUID()}`, gpu_enabled: false, memory_write_enabled: false }, 201)).environment.id;
    created.add(automationEnvironment);
    const triggers = [
      { type: 'cron', config: { schedule: '0 3 * * *', timezone: 'America/New_York' } },
      { type: 'github', config: { event: 'pull_request.opened' } },
    ];
    async function configureAutomation(settings: { description?: string; prompt?: string; maxRuns?: number; agent?: boolean; checks?: boolean }) {
      await writeFile(join(directory, 'main.tf'), `
terraform {
 required_providers { replicas = { source = "replicas-group/replicas" } }
}
provider "replicas" {}
resource "replicas_automation" "test" {
 environment_id             = ${JSON.stringify(automationEnvironment)}
 name                       = "Terraform acceptance automation"
 prompt                     = ${JSON.stringify(settings.prompt ?? 'Check for outdated dependencies.')}
 triggers                   = ${JSON.stringify(JSON.stringify(triggers))}
 workspace_lifecycle_policy = "archive_when_done"
 debounce_seconds           = 60
 ${settings.description ? `description = ${JSON.stringify(settings.description)}` : ''}
 ${settings.maxRuns ? `max_runs = ${settings.maxRuns}` : ''}
 ${settings.agent ? 'agent_provider = "claude"\n goal_mode = true' : ''}
 ${settings.checks ? 'github_check_names = ["ci/test"]' : ''}
}
`);
    }
    await configureAutomation({ description: 'First description', maxRuns: 5, agent: true, checks: true });
    await run(['validate']);
    await run(['apply', '-auto-approve']);
    const automation = await state('replicas_automation');
    expect(automation.description).toBe('First description');
    expect(automation.enabled).toBe(true);
    expect(automation.workspace_lifecycle_policy).toBe('archive_when_done');
    expect(automation.debounce_seconds).toBe(60);
    let record = (await api(`/automations/${automation.id}`)).automation;
    expect(record.environment_id).toBe(automationEnvironment);
    expect(record.max_runs).toBe(5);
    expect(record.github_check_names).toEqual(['ci/test']);
    expect(record.agent_provider).toBe('claude');
    expect(record.goal_mode).toBe(true);
    expect(await run(['plan', '-detailed-exitcode'])).toContain('No changes.');

    await configureAutomation({ description: undefined, prompt: 'Check dependencies again.', agent: false, checks: false });
    await run(['apply', '-auto-approve']);
    expect((await state('replicas_automation')).id).toBe(automation.id);
    record = (await api(`/automations/${automation.id}`)).automation;
    expect(record.prompt).toBe('Check dependencies again.');
    expect(record.description).toBeNull();
    expect(record.max_runs).toBeNull();
    expect(record.agent_provider).toBeNull();
    expect(record.goal_mode).toBeNull();
    expect(record.github_check_names).toEqual([]);
    expect(await run(['plan', '-detailed-exitcode'])).toContain('No changes.');

    await run(['state', 'rm', 'replicas_automation.test']);
    await run(['import', 'replicas_automation.test', automation.id]);
    const importedAutomation = await state('replicas_automation');
    expect(importedAutomation.id).toBe(automation.id);
    expect(importedAutomation.environment_id).toBe(automationEnvironment);
    expect(JSON.parse(importedAutomation.triggers)).toEqual(triggers);
    expect(importedAutomation.github_check_names).toEqual([]);
    expect(await run(['plan', '-detailed-exitcode'])).toContain('No changes.');

    await run(['destroy', '-auto-approve']);
    await api(`/automations/${automation.id}`, 'GET', undefined, 404);

    await configure({ typoSetting: true });
    expect(await run(['plan'], 1)).toContain('HTTP 400');
    expect(await state()).toBeUndefined();
  } finally {
    for (const id of [...automations].reverse()) {
      const response = await fetch(`${endpoint}/v1/automations/${id}`, { method: 'DELETE', headers: { Authorization: `Bearer ${process.env.REPLICAS_API_KEY}` } });
      if (![200, 404].includes(response.status)) throw new Error(`Local automation cleanup failed for ${id}: ${response.status} ${await response.text()}`);
    }
    for (const id of [...created].reverse()) {
      const response = await fetch(`${endpoint}/v1/environments/${id}`, { method: 'DELETE', headers: { Authorization: `Bearer ${process.env.REPLICAS_API_KEY}` } });
      if (![200, 404].includes(response.status)) throw new Error(`Local cleanup failed for ${id}: ${response.status} ${await response.text()}`);
    }
    await rm(directory, { recursive: true, force: true });
  }
}, 180_000);
