"""Theme, language and currency of the panel belong to the account, not to a browser."""

import sqlalchemy as sa
from alembic import op

revision = "9c1d5a7e42b8"
down_revision = "4e8b2c7d91a3"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.add_column("users", sa.Column("theme", sa.String(length=8), nullable=True))
    op.add_column("users", sa.Column("lang", sa.String(length=2), nullable=True))
    op.add_column("users", sa.Column("finance_currency", sa.String(length=8), nullable=True))


def downgrade() -> None:
    op.drop_column("users", "finance_currency")
    op.drop_column("users", "lang")
    op.drop_column("users", "theme")
