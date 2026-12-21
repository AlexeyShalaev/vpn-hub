"""Record the AmneziaWG build per installed protocol. No backfill: existing rows stay unknown."""

import sqlalchemy as sa
from alembic import op

revision = "c9f07857b58c"
down_revision = "5b1f0c2e8a47"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.add_column("server_protocols", sa.Column("build_id", sa.String(48)))
    op.add_column("server_protocols", sa.Column("build_image", sa.String(160)))
    op.add_column("server_protocols", sa.Column("observed_image", sa.String(160)))


def downgrade() -> None:
    op.drop_column("server_protocols", "observed_image")
    op.drop_column("server_protocols", "build_image")
    op.drop_column("server_protocols", "build_id")
