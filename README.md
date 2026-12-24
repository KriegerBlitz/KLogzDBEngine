# kwal

A bitcask-style database engine with an append only WAL. For now, it can do get and put with a binary codec. An html codec with a special parser is planned. Await it, ye heathens.

Testing: As of now, db is immune to any-byte corruption. It will also refuse to write to a file of the wrong
version or of a different format. This is verified by TestVerifyCorruption in db_test.go

Also, it can handle a crash at any point during a write. Two checksums really helps with that. Although 8 
bytes on a record header for checksums does seem excessive, the first one ensures the header can be trusted,
and the second one ensures the value isn't corrupt. The checksums are also cannibalistic, which is fine.
This part is verified by TestRecoversFromTornWrite. The safety, not the cannibalism.

## Future Plans:

Basically, how .kwal works is the file header is this:
```
<!--KLOG:V001-->
<!DOCTYPE html>
<html>
<head>
    <script>
        // Viewer and WAL parser
    </script>
</head>
<body>
<div id="wal" hidden>
(base64 encoded WAL data)
<!--Note that there's no /div-->
```

html doesn't technically require me to close the last div, so I can make the 
file append-only.

To render this in human-readable form, literally all you have to do is change 
.klog to .html and double-click.

Not even mentioning the selling point, THE MULTIVERSE TIME TRAVEL
I got the idea from playing this game, 5D chess with multiverse timeStamp travel


Okay, so it's a bit derivative, but it's not like I stole the source code.
Plus, this could probably have some sort of use, maybe.

How it'll work:
A 'put' record has three bits: The key, the value, and a pointer to the parent rec. 
If the pointer is a certain value the old one doesn't exist. So you can literally 
reverse a particular key to its previous value as much as you want, without even a 
command. It can just be a feature of the viewer.

A 'jmp' record lets u move ur 'pointer', so to speak, to any previous record. Any
changes you make will be in a SEPARATE UNIVERSE!!

This obviously doesn't support compaction, so it only works on small DBs.