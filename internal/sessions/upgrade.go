package sessions

const Upgrade = `
ALTER TABLE desk_connections RENAME COLUMN terminal TO host_type;
ALTER TABLE desk_connections RENAME COLUMN terminal_session TO host_ref;
ALTER TABLE desk_connections RENAME COLUMN pane TO surface;
ALTER TABLE desk_windows RENAME TO desk_routes;
ALTER TABLE desk_routes RENAME COLUMN window_id TO target;
ALTER TABLE desk_routes ADD COLUMN host TEXT NOT NULL DEFAULT 'agterm';
ALTER TABLE desk_launches RENAME COLUMN terminal_session TO host_ref;
ALTER TABLE launch_evidence RENAME COLUMN terminal TO host_ref;
ALTER TABLE launch_evidence RENAME COLUMN pane TO surface;`
