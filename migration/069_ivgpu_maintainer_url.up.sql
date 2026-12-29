UPDATE connector_clients
SET maintainer_url = 'https://github.com/SchedulerTeam/Scheduler/tree/master/integrations/ivgpu',
    updated_at = NOW()
WHERE integration_mode = 'managed_parser'
  AND parser_id = 'ivgpu'
  AND maintainer_url = 'https://github.com/J0es1ick/Scheduler/tree/master/integrations/ivgpu';
