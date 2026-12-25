"""What Hub needs to move a server to another address: its SSH host key, the address before, the files given out."""

import sqlalchemy as sa
from alembic import op

revision = "6e3b9d0c74fa"
down_revision = "8d4a1f6c2e97"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.add_column("servers", sa.Column("ssh_host_key", sa.Text(), nullable=True))
    op.add_column("servers", sa.Column("previous_ip", sa.String(length=64), nullable=True))
    op.add_column("servers", sa.Column("ip_changed_at", sa.Float(), nullable=True))
    op.add_column("device_configs", sa.Column("handed_ip", sa.String(length=64), nullable=True))


def downgrade() -> None:
    op.drop_column("device_configs", "handed_ip")
    op.drop_column("servers", "ip_changed_at")
    op.drop_column("servers", "previous_ip")
    op.drop_column("servers", "ssh_host_key")
