# kwal

A bitcask-style database engine with an append only WAL. Compatible with SQL.

The WAL IS the persistent storage, in addition to a .kdb file which is updated whenever the WAL gets too long. This is the bitcask-style.