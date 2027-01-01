"""A device may have several programs, each with keys of its own."""

import sqlalchemy as sa
from alembic import op

revision = "b27f4c0e9d15"
down_revision = "5d2f8a61c9e4"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.add_column("device_apps", sa.Column("program", sa.String(24), nullable=True))
    op.execute("UPDATE device_apps SET program = CASE kind WHEN 'app' THEN 'vpnhub' ELSE 'link' END")
    op.alter_column("device_apps", "program", nullable=False)
    op.drop_constraint("device_apps_pkey", "device_apps", type_="primary")
    op.create_primary_key("device_apps_pkey", "device_apps", ["device_id", "program"])
    op.add_column("device_configs", sa.Column("program", sa.String(24), nullable=True))
    # the app or the link managed every key of its device; who opens the other keys is not known
    op.execute("UPDATE device_configs SET program = ''")
    op.execute(
        "UPDATE device_configs SET program = a.program FROM device_apps a WHERE a.device_id = device_configs.device_id"
    )
    op.alter_column("device_configs", "program", nullable=False)


def downgrade() -> None:
    op.drop_column("device_configs", "program")
    # one program for a device again: the one that was connected last
    op.execute(
        "DELETE FROM device_apps a USING device_apps b WHERE a.device_id = b.device_id "
        "AND (a.connected_at, a.program) < (b.connected_at, b.program)"
    )
    op.drop_constraint("device_apps_pkey", "device_apps", type_="primary")
    op.create_primary_key("device_apps_pkey", "device_apps", ["device_id"])
    op.drop_column("device_apps", "program")
