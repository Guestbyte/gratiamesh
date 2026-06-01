window.__dict = {
  common: {
    cancel: 'Cancel', save: 'Save', create: 'Create', delete: 'Delete', edit: 'Edit',
    confirm: 'Confirm', close: 'Close', search: 'Search...', loading: 'Loading...',
    error: 'Error', yes: 'Yes', no: 'No', active: 'Active', inactive: 'Inactive',
    status: 'Status', name: 'Name', type: 'Type', actions: 'Actions', none: 'None',
    back: 'Back', refresh: 'Refresh', logout: 'Log out', login: 'Log in',
    welcome: 'Welcome', dashboard: 'Dashboard', chat: 'Chat', agents: 'Agents',
    knowledge: 'Knowledge', datasources: 'Datasources', llms: 'LLM Providers',
    users: 'Users', settings: 'Settings', dlq: 'Dead Letter Queue', metrics: 'Metrics',
    apiDocs: 'API Docs', management: 'Management', configuration: 'Configuration',
    system: 'System', version: 'Version', health: 'Health', healthy: 'Healthy',
    degraded: 'Degraded', unavailable: 'Unavailable', checking: 'Checking...',
    enabled: 'Enabled', disabled: 'Disabled', toggleTheme: 'Toggle theme',
  },
  login: {
    title: 'GratiaMesh', subtitle: 'Sign in to continue',
    emailPlaceholder: 'Email or username', passwordPlaceholder: 'Password',
    submit: 'Sign in', invalidCredentials: 'Invalid credentials',
    connectionError: 'Connection error',
  },
  agents: {
    title: 'Agents', newAgent: 'New Agent',
    noAgents: 'No agents configured. Create the first one with the "New Agent" button.',
    indicator: 'Indicator', agentType: 'Type', llm: 'LLM',
    createTitle: 'Create Agent', editTitle: 'Edit Agent',
    identifierPlaceholder: 'Unique identifier', namePlaceholder: 'Display name',
    systemPromptPlaceholder: 'System prompt', noLlmAssigned: 'No LLM assigned',
    chat: 'Chat', rag: 'RAG (with knowledge)', external: 'External (API)',
    deleteConfirm: 'Delete this agent?', deleteBlocked: 'Cannot delete: agents are using this LLM',
    duplicate: 'Duplicate', duplicateTitle: 'Duplicate Agent',
  },
  llms: {
    title: 'Language Models', newLlm: 'New LLM',
    noLlms: 'No LLMs configured. Create the first one.',
    provider: 'Provider', model: 'Model',
    createTitle: 'New LLM', editTitle: 'Edit LLM',
    namePlaceholder: 'gpt-4o', modelPlaceholder: 'gpt-4o',
    baseUrlPlaceholder: 'https://api.openai.com/v1', apiKeyPlaceholder: 'sk-...',
    maxInputPlaceholder: '128000', maxOutputPlaceholder: '4096', tempPlaceholder: '1.0',
    deleteConfirm: 'Delete this LLM?',
    duplicate: 'Duplicate', duplicateTitle: 'Duplicate LLM',
    tabs: { gratia: 'GratiaMesh LLMs', bifrost: 'Bifrost Providers', playground: 'Playground' },
  },
  users: {
    title: 'Users', newUser: 'New User', noUsers: 'No registered users.',
    email: 'Email', role: 'Role', userRole: 'User', adminRole: 'Admin',
    createTitle: 'Create User', editTitle: 'Edit User',
    namePlaceholder: 'Name', passwordPlaceholder: 'Password',
    deleteConfirm: 'Delete this user?',
    duplicate: 'Duplicate', duplicateTitle: 'Duplicate User',
  },
  chat: {
    title: 'Chat', searchSession: 'Search session...',
    noSessions: 'No sessions. Create a new one.', selectAgent: 'Select an agent',
    noSessionActive: 'No active session', newSession: 'New Session',
    selectAgentLabel: 'Select an agent:', typeMessage: 'Type your message...',
    thinking: 'Thinking...', noResponse: '(no response)',
    attachKnowledge: 'Attach Knowledge',
    attachSoon: 'Attach knowledge: select knowledge items (coming soon)',
  },
  knowledge: {
    title: 'Knowledge', uploadDoc: 'Upload Document',
    searchDocs: 'Search documents...', all: 'All', ready: 'Ready',
    extracting: 'Extracting', error: 'Error', pending: 'Pending',
    noDocs: 'No documents. Upload the first one.',
    uploadTitle: 'Upload Document',
    dropzoneText: 'Drag files here or click to select',
    uploading: 'Uploading...', uploadError: 'Upload error',
    detailTitle: 'Document', extractedText: 'Extracted Text',
    noText: '(no text extracted)', reindex: 'Reindex',
    deleteConfirm: 'Delete this document?', reindexConfirm: 'Reindex this document?',
    duplicate: 'Duplicate', duplicateTitle: 'Duplicate knowledge collection',
  },
  datasources: {
    title: 'Datasources', newDatasource: 'New Datasource',
    noDatasources: 'No datasources configured.',
    createTitle: 'Create Datasource',
    namePlaceholder: 'Name', hostPlaceholder: 'Host', portPlaceholder: 'Port',
    databasePlaceholder: 'Database', usernamePlaceholder: 'Username',
    passwordPlaceholder: 'Password', deleteConfirm: 'Delete this datasource?',
  },
  settings: {
    title: 'Settings', systemInfo: 'System Information',
    apiDocs: 'API Docs', openapi: 'OpenAPI', account: 'Account',
    logoutDesc: 'Close your current session and return to the login screen.',
    logoutBtn: 'Log out',
  },
  metrics: {
    title: 'System Metrics', uptime: 'Uptime', memory: 'Memory',
    goroutines: 'Goroutines', health: 'Health', status: 'status',
    seconds: 'seconds', bytesAlloc: 'bytes alloc', active: 'active',
    prometheus: 'Prometheus /metrics',
  },
  dlq: {
    title: 'Dead Letter Queue', allTypes: 'All types',
    ingestKnowledge: 'Ingest Knowledge', agentRun: 'Agent Run',
    reconcileBifrost: 'Reconcile Bifrost', refresh: 'Refresh',
    noJobs: 'No failed jobs. The queue is clean.',
    type: 'Type', args: 'Args', attempts: 'Attempts', error: 'Error',
    kind: 'Kind', created: 'Created',
    retryConfirm: 'Retry this job?', deleteConfirm: 'Delete this job from the DLQ?',
  },
};
window.t = function (key, fallback) {
  const parts = key.split('.');
  let val = window.__dict;
  for (const p of parts) {
    val = val?.[p];
    if (val === undefined) break;
  }
  return val !== undefined ? val : (fallback !== undefined ? fallback : key);
};
