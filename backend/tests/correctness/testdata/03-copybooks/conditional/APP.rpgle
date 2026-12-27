**FREE
/if defined(TEST)
/copy copybooks/test.rpgleinc
/else
/copy copybooks/live.rpgleinc
/endif
sendTest();
/if not defined(TEST)
sendLive();
/endif
*inlr = *on;
