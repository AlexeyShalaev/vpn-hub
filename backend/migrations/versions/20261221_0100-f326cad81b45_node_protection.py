"""Per-server protection and optimistic concurrency."""

import sqlalchemy as sa
from alembic import op

revision = "f326cad81b45"
down_revision = "acdcfe917c16"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.add_column("servers", sa.Column("protection_mode", sa.String(12), nullable=False, server_default="normal"))
    op.add_column("servers", sa.Column("protection_revision", sa.Integer(), nullable=False, server_default="0"))


def downgrade() -> None:
    if op.get_bind().scalar(sa.text("SELECT count(*) FROM servers WHERE protection_mode <> 'normal'")):
        raise RuntimeError("Protected servers require explicit owner action before downgrade")
    op.drop_column("servers", "protection_revision")
    op.drop_column("servers", "protection_mode")
