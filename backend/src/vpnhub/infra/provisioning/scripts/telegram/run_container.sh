# No log: telemt prints the links of people to it. No rights: the program only opens connections.
sudo docker run -d \
--log-driver none \
--restart always \
--cap-drop ALL \
--security-opt no-new-privileges \
--memory 256m \
--ulimit nofile=65536:65536 \
-p $TELEGRAM_PORT:8443/tcp \
--name $CONTAINER_NAME $CONTAINER_NAME
